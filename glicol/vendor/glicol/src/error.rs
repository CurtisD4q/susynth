use glicol_parser::Rule;
use pest::error::Error;
pub use pest::error::ErrorVariant;

#[derive(Debug)]
pub enum EngineError {
    ParsingError(pest::error::Error<glicol_parser::Rule>),
    NonExistReference(String),
    NonExsitSample(String),
    /// susynth-glicol: a node the code has that cannot be made: the chain
    /// it is in, the node as the code names it, and what is wrong with it.
    /// These used to stop the whole engine (vendor/PATCHES.md).
    BadNode(String, String, String),
}

impl std::convert::From<Error<Rule>> for EngineError {
    fn from(err: Error<Rule>) -> EngineError {
        EngineError::ParsingError(err)
    }
}

// pub fn encode_error_info(e) -> [u8; 256] {

// }

pub fn get_error_info(e: Error<Rule>) -> (Vec<Rule>, Vec<Rule>) {
    match e.variant {
        ErrorVariant::ParsingError {
            positives,
            negatives,
        } => return (positives, negatives),
        _ => {
            unimplemented!();
        }
    }
}
