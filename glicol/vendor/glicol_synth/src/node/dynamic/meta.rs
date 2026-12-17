use crate::{BoxedNodeSend, Buffer, Input, Message, Node, NodeData};
use hashbrown::HashMap;
use rhai::{Array, Dynamic, Engine, OptimizationLevel, Scope, AST};

/// susynth-glicol: the most a script may do in one block before it is
/// stopped: a loop without end would otherwise hold the sound for good.
/// A script that fills its 128 samples with a few sums each does about
/// two thousand.
const MAX_OPERATIONS: u64 = 500_000;

pub struct Meta<const N: usize> {
    sr: usize,
    // phase: usize,
    pub code: String,
    pub backup: String,
    ast: AST,
    scope: Scope<'static>,
    engine: Engine,
    input_order: Vec<usize>,
}

impl<const N: usize> Meta<N> {
    pub fn new() -> Self {
        let phase: usize = 0;
        let mut scope = Scope::new();
        let output = Vec::<Dynamic>::with_capacity(N);

        scope
            .push("phase", phase as f32)
            .push("x0", 0.0 as f32)
            .push("x1", 0.0 as f32)
            .push("x2", 0.0 as f32)
            .push("x3", 0.0 as f32)
            .push("y0", 0.0 as f32)
            .push("y1", 0.0 as f32)
            .push("y2", 0.0 as f32)
            .push("y3", 0.0 as f32)
            .push("z0", 0.0 as f32)
            .push("z1", 0.0 as f32)
            .push("z2", 0.0 as f32)
            .push("z3", 0.0 as f32)
            .push("a", 0.0 as f32)
            .push("b", 0.0 as f32)
            .push("c", 0.0 as f32)
            .push("d", 0.0 as f32)
            .push("e", 0.0 as f32)
            .push("f", 0.0 as f32)
            .push("g", 0.0 as f32)
            .push("h", 0.0 as f32)
            .push("i", 0.0 as f32)
            .push("j", 0.0 as f32)
            .push("k", 0.0 as f32)
            .push("l", 0.0 as f32)
            .push("m", 0.0 as f32)
            .push("n", 0.0 as f32)
            .push("o", 0.0 as f32)
            .push("p", 0.0 as f32)
            .push("q", 0.0 as f32)
            .push("r", 0.0 as f32)
            .push("s", 0.0 as f32)
            .push("t", 0.0 as f32)
            .push("u", 0.0 as f32)
            .push("v", 0.0 as f32)
            .push("w", 0.0 as f32)
            .push("x", 0.0 as f32)
            .push("y", 0.0 as f32)
            .push("z", 0.0 as f32)
            .push("freq", 0.0 as f32)
            .push("freq2", 0.0 as f32)
            .push("output", output);

        let mut engine = Engine::new();
        engine.set_optimization_level(OptimizationLevel::Full);
        engine.set_max_operations(MAX_OPERATIONS); // susynth-glicol
        let ast = engine.compile("").unwrap();

        Self {
            sr: 44100,
            engine,
            scope,
            code: "".to_owned(),
            backup: "".to_owned(),
            ast,
            // phase,
            input_order: Vec::new(),
        }
    }

    pub fn sr(self, sr: usize) -> Self {
        Self { sr, ..self }
    }

    pub fn code(mut self, code: String) -> Self {
        match self.engine.compile(&code) {
            Ok(a) => self.ast = a,
            _ => {}
        };
        Self { code, ..self }
    }

    // susynth-glicol: see vendor/PATCHES.md, "meta".
    /// What is wrong with a script, if it cannot run: it does not read as
    /// Rhai, or it fails on a block of silence (a name nothing gave a
    /// value, a place past the end of output). It used to stop the engine.
    pub fn check(code: &str, sr: usize) -> Result<(), String> {
        let mut m = Meta::<N>::new();
        m.scope.push("sr", sr as f32);
        let ast = m.engine.compile(code).map_err(|e| e.to_string())?;
        let mut input = Array::new();
        for _ in 0..N {
            input.push(Dynamic::from_float(0.0));
        }
        m.scope.set_or_push("input", input);
        // a script that never ends is stopped, here and as it plays
        m.engine.set_max_operations(MAX_OPERATIONS);
        match m.engine.eval_ast_with_scope::<Array>(&mut m.scope, &ast) {
            Ok(_) => Ok(()),
            Err(e) => Err(e.to_string()),
        }
    }

    pub fn to_boxed_nodedata(mut self, channels: usize) -> NodeData<BoxedNodeSend<N>, N> {
        self.scope.push("sr", self.sr as f32);
        NodeData::multi_chan_node(channels, BoxedNodeSend::<N>::new(self))
    }
}

impl<const N: usize> Node<N> for Meta<N> {
    fn process(&mut self, inputs: &mut HashMap<usize, Input<N>>, output: &mut [Buffer<N>]) {
        if inputs.len() > 0 {
            let mut arr = Array::new();
            for i in 0..N {
                arr.push(Dynamic::from_float(
                    inputs[&self.input_order[0]].buffers()[0][i],
                ));
            }
            self.scope.set_or_push("input", arr);
            // self.engine.optimize_ast();
        }
        // susynth-glicol: a script that fails as it plays is silence for
        // that block (it stopped the engine), and so is what it leaves out
        output[0].iter_mut().for_each(|s| *s = 0.0);
        let result = match self
            .engine
            .eval_ast_with_scope::<Array>(&mut self.scope, &self.ast)
        {
            Ok(r) => r,
            Err(_) => return,
        };
        for (i, v) in result.iter().take(N).enumerate() {
            if let Ok(v) = v.as_float() {
                if v.is_finite() {
                    output[0][i] = v;
                }
            }
        }
        // self.phase += N;
    }
    fn send_msg(&mut self, info: Message) {
        match info {
            Message::SetToSymbol(pos, s) => match pos {
                0 => {
                    match self.engine.compile(&s) {
                        Ok(a) => self.ast = a,
                        _ => {}
                    };
                }
                _ => {}
            },
            Message::Index(i) => self.input_order.push(i),
            Message::IndexOrder(pos, index) => self.input_order.insert(pos, index),
            Message::ResetOrder => {
                self.input_order.clear();
            }
            _ => {}
        }
    }
}
