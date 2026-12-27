//! Host-only validator. The WASM runtime never links wasmparser.
use std::io::{self, Read};
use wasmparser::{ValType, Validator, WasmFeatures, types::EntityType};

fn main() -> Result<(), Box<dyn std::error::Error>> {
    let mut bytes = Vec::new();
    io::stdin().read_to_end(&mut bytes)?;
    // Includes instructions and the post-MVP DataCount section, even if unused.
    let validated = Validator::new_with_features(WasmFeatures::MVP).validate_all(&bytes)?;
    let types = validated.as_ref();
    for (name, export) in types.core_exports().ok_or("expected core WASM")? {
        if let EntityType::Func(id) = export {
            let sig = types[id].unwrap_func();
            if sig
                .params()
                .iter()
                .chain(sig.results())
                .any(|t| *t != ValType::I32)
            {
                return Err(format!("non-i32 WASM export {name}").into());
            }
        } else if !matches!(export, EntityType::Memory(_)) || name != "memory" {
            return Err(format!("unexpected WASM export {name}").into());
        }
    }
    if types.memory_count() != 1 {
        return Err("expected one linear memory".into());
    }
    let memory = types.memory_at(0);
    println!(
        "{} {}",
        memory.initial,
        memory.maximum.ok_or("missing memory maximum")?
    );
    Ok(())
}
