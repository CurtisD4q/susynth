// susynth-glicol: see vendor/PATCHES.md, "reverb". This file is in Glicol
// 0.13.4 but not built there (its mod line is commented out, and the
// freeverb crate it needs is not a dependency). It is built here, with its
// five numbers given when it is made, as the parser reads them:
//
//     reverb dampening room_size width wet dry
use crate::{BoxedNodeSend, Buffer, Input, Message, Node, NodeData};
use hashbrown::HashMap;

pub struct Reverb {
    fv: freeverb::Freeverb,
    input_order: Vec<usize>,
}

impl Reverb {
    pub fn new() -> Self {
        Self {
            fv: freeverb::Freeverb::new(44100),
            input_order: Vec::new(),
        }
    }
    pub fn sr(self, sr: usize) -> Self {
        Self {
            fv: freeverb::Freeverb::new(sr),
            ..self
        }
    }
    /// The reverb's numbers, in the order the code gives them.
    pub fn paras(mut self, dampening: f32, room_size: f32, width: f32, wet: f32, dry: f32) -> Self {
        self.set(0, dampening);
        self.set(1, room_size);
        self.set(2, width);
        self.set(3, wet);
        self.set(4, dry);
        self
    }
    fn set(&mut self, pos: u8, value: f32) {
        // out of range they make the reverb ring without end, or louder each time round
        let v = if value.is_finite() { value.clamp(0.0, 1.0) as f64 } else { 0.0 };
        match pos {
            0 => self.fv.set_dampening(v),
            1 => self.fv.set_room_size(v),
            2 => self.fv.set_width(v),
            3 => self.fv.set_wet(v),
            4 => self.fv.set_dry(v),
            _ => {}
        }
    }
    pub fn to_boxed_nodedata<const N: usize>(self, channels: usize) -> NodeData<BoxedNodeSend<N>, N> {
        NodeData::multi_chan_node(channels, BoxedNodeSend::<N>::new(self))
    }
}

impl<const N: usize> Node<N> for Reverb {
    fn process(&mut self, inputs: &mut HashMap<usize, Input<N>>, output: &mut [Buffer<N>]) {
        let input = match self.input_order.first().and_then(|i| inputs.get(i)) {
            Some(input) => input,
            None => match inputs.values().next() {
                Some(input) => input,
                None => return,
            },
        };
        let bufs = input.buffers();
        if bufs.is_empty() {
            return;
        }
        let right = if bufs.len() > 1 { 1 } else { 0 }; // a mono sound is on both sides
        for i in 0..N {
            // a sound far too small to hear goes in with it, so that what
            // rings on after a sound has ended never falls to numbers a
            // processor is slow with
            let out = self.fv.tick((bufs[0][i] as f64 + 1e-18, bufs[right][i] as f64 + 1e-18));
            output[0][i] = out.0 as f32;
            if output.len() > 1 {
                output[1][i] = out.1 as f32;
            }
        }
    }

    fn send_msg(&mut self, info: Message) {
        match info {
            Message::SetToNumber(pos, value) => self.set(pos, value),
            Message::Index(i) => self.input_order.push(i),
            Message::IndexOrder(pos, index) => self.input_order.insert(pos, index),
            Message::ResetOrder => {
                self.input_order.clear();
            }
            _ => {}
        }
    }
}
