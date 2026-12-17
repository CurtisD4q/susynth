use crate::{BoxedNodeSend, Buffer, Input, Message, Node, NodeData};
use hashbrown::HashMap;
// use evalexpr::*;
use fasteval::Compiler;
use fasteval::Evaler; // use this trait so we can call eval().
use std::collections::BTreeMap; // use this trait so we can call compile().
                                // use fasteval::eval_compiled;

pub struct Eval<const N: usize> {
    pub sr: usize,
    pub bpm: f32,
    phase: usize,
    // code: String,
    // precompiled: evalexpr::Node,
    var: Vec<String>,
    map: BTreeMap<String, f64>,
    compiled: Vec<fasteval::Instruction>,
    parser: fasteval::Parser,
    slab: Vec<fasteval::Slab>,
    input_order: Vec<usize>,
}

/// A script made ready to run: one piece for each `name := arithmetic;`,
/// and the last, whose value is the sound.
struct Program {
    var: Vec<String>,
    slab: Vec<fasteval::Slab>,
    compiled: Vec<fasteval::Instruction>,
}

impl Program {
    fn compile(
        parser: &fasteval::Parser,
        code: &str,
        known: &BTreeMap<String, f64>,
    ) -> Result<Program, String> {
        let mut p = Program {
            var: vec![],
            slab: vec![],
            compiled: vec![],
        };
        let mut map = known.clone(); // run once, to find a name with no value
        let lines: Vec<&str> = code.split(';').collect();
        for (i, line) in lines.iter().enumerate() {
            let last = i == lines.len() - 1;
            let (name, body) = match line.split_once(":=") {
                Some((n, b)) => (Some(n.split_whitespace().collect::<String>()), b),
                None => (None, *line),
            };
            if !last && name.is_none() {
                return Err(format!("\"{}\" gives its value to nothing: write name := {}", line.trim(), line.trim()));
            }
            if last && name.is_some() {
                return Err("its last part is the sound, so it is arithmetic alone, with no :=".to_string());
            }
            if body.trim().is_empty() {
                return Err(if last {
                    "it ends with nothing for the sound: the last part, after the last ;, is the sound".to_string()
                } else {
                    "a := has nothing after it".to_string()
                });
            }
            let mut slab = fasteval::Slab::new();
            let compiled = parser
                .parse(body, &mut slab.ps)
                .map_err(|e| format!("\"{}\" does not read as arithmetic ({})", body.trim(), e))?
                .from(&slab.ps)
                .compile(&slab.ps, &mut slab.cs);
            let v = compiled
                .eval(&slab, &mut map)
                .map_err(|e| format!("\"{}\" cannot be worked out ({}); a script has in, phase, sr, x, y, z, PI, E and the names it gives with :=", body.trim(), e))?;
            if let Some(name) = name {
                map.insert(name.clone(), v);
                p.var.push(name);
            }
            p.slab.push(slab);
            p.compiled.push(compiled);
        }
        Ok(p)
    }
}

impl<const N: usize> Eval<N> {
    pub fn new() -> Self {
        let parser = fasteval::Parser::new();
        // let mut slab = fasteval::Slab::new();

        let mut map: BTreeMap<String, f64> = BTreeMap::new();
        map.insert("x".to_string(), 0.0);
        map.insert("y".to_string(), 0.0);
        map.insert("z".to_string(), 0.0);
        map.insert("sr".to_string(), 44100.);
        // susynth-glicol: what a script may read from the start: the input
        // (0 with none), the sample count, and the constants expr had
        map.insert("in".to_string(), 0.0);
        map.insert("phase".to_string(), 0.0);
        map.insert("PI".to_string(), std::f64::consts::PI);
        map.insert("E".to_string(), std::f64::consts::E);

        // let compiled = parser.parse("0.0", &mut slab.ps).unwrap().from(&slab.ps).compile(&slab.ps, &mut slab.cs);

        Self {
            sr: 44100,
            bpm: 120.,
            phase: 0,
            map,
            parser,
            var: vec![],
            slab: vec![],
            compiled: vec![],
            input_order: Vec::new(),
        }
    }

    pub fn sr(mut self, sr: usize) -> Self {
        self.map.insert("sr".to_string(), sr as f64);
        // self.context.set_value("sr".to_owned(), Value::Int(sr as i64)).unwrap();
        Self { sr, ..self }
    }

    pub fn bpm(self, bpm: f32) -> Self {
        Self { bpm, ..self }
    }

    // susynth-glicol: a script that cannot run is not taken (it used to stop
    // the whole engine); see vendor/PATCHES.md, "eval and expr".
    pub fn code(mut self, code: String) -> Self {
        if let Ok(p) = Program::compile(&self.parser, &code, &self.map) {
            self.var = p.var;
            self.slab = p.slab;
            self.compiled = p.compiled;
        }
        self
    }

    /// What is wrong with a script, if it cannot run: it does not read as
    /// arithmetic, or it uses a name nothing has given a value.
    pub fn check(code: &str) -> Result<(), String> {
        let e = Eval::<N>::new();
        Program::compile(&e.parser, code, &e.map).map(|_| ())
    }

    pub fn to_boxed_nodedata(self, channels: usize) -> NodeData<BoxedNodeSend<N>, N> {
        // self.scope.push("sr", self.sr as f32);
        NodeData::multi_chan_node(channels, BoxedNodeSend::<N>::new(self))
    }
}

impl<const N: usize> Node<N> for Eval<N> {
    fn process(&mut self, inputs: &mut HashMap<usize, Input<N>>, output: &mut [Buffer<N>]) {
        for i in 0..N {
            if inputs.len() > 0 {
                self.map.insert(
                    "in".to_owned(),
                    inputs[&self.input_order[0]].buffers()[0][i] as f64,
                );
            }
            self.map.insert("phase".to_owned(), self.phase as f64);
            // output[0][i] = self.compiled.eval(&self.slab, &mut self.map).unwrap() as f32;
            // output[0][i] = fasteval::ez_eval(&self.code, &mut self.map).unwrap() as f32;

            for (j, ins) in self.compiled.iter().enumerate() {
                // println!("i is {}", j);
                // susynth-glicol: what cannot be worked out is silence
                let v = ins.eval(&self.slab[j], &mut self.map).unwrap_or(0.0);
                if j < self.compiled.len() - 1 {
                    if let Some(name) = self.var.get(j) {
                        self.map.insert(name.clone(), v);
                    }
                } else {
                    output[0][i] = if v.is_finite() { v as f32 } else { 0.0 };
                }
            }
            self.phase += 1;
        }
    }

    fn send_msg(&mut self, info: Message) {
        match info {
            Message::SetToSymbol(pos, s) => {
                match pos {
                    0 => {
                        // a script that cannot run leaves the last one playing
                        if let Ok(p) = Program::compile(&self.parser, &s, &self.map) {
                            self.var = p.var;
                            self.slab = p.slab;
                            self.compiled = p.compiled;
                        }
                    }
                    _ => {}
                }
            }
            Message::Index(i) => self.input_order.push(i),
            Message::IndexOrder(pos, index) => self.input_order.insert(pos, index),
            Message::ResetOrder => {
                self.input_order.clear();
            }
            _ => {}
        }
    }
}
