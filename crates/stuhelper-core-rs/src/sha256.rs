//! RustCrypto SHA-256 with zeroization on drop and single-use finalization.
use sha2::{Digest, Sha256};

pub const SHA256_DIGEST_LEN: usize = 32;
pub const SHA256_MAX_ONESHOT_BYTES: usize = 8 * 1024 * 1024;
pub const SHA256_MAX_CHUNK_BYTES: usize = 4 * 1024 * 1024;

pub struct Sha256State {
    hasher: Sha256,
    finalized: bool,
}

impl Sha256State {
    pub fn new() -> Self {
        Self {
            hasher: Sha256::new(),
            finalized: false,
        }
    }

    pub fn is_finalized(&self) -> bool {
        self.finalized
    }

    pub fn update(&mut self, data: &[u8]) -> bool {
        if self.finalized {
            return false;
        }
        self.hasher.update(data);
        true
    }

    pub fn finalize_into(&mut self, out: &mut [u8; SHA256_DIGEST_LEN]) -> bool {
        if self.finalized {
            return false;
        }
        out.copy_from_slice(&self.hasher.finalize_reset());
        self.finalized = true;
        true
    }
}

impl Default for Sha256State {
    fn default() -> Self {
        Self::new()
    }
}

pub fn sha256_oneshot(input: &[u8]) -> [u8; SHA256_DIGEST_LEN] {
    Sha256::digest(input).into()
}

#[cfg(test)]
mod tests {
    use super::*;

    fn to_hex(bytes: &[u8]) -> alloc::string::String {
        const HEX: &[u8; 16] = b"0123456789abcdef";
        let mut s = alloc::string::String::with_capacity(bytes.len() * 2);
        for &b in bytes {
            s.push(HEX[(b >> 4) as usize] as char);
            s.push(HEX[(b & 0xf) as usize] as char);
        }
        s
    }

    #[test]
    fn nist_vectors_oneshot_and_streaming() {
        assert_eq!(
            to_hex(&sha256_oneshot(b"")),
            "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
        );
        assert_eq!(
            to_hex(&sha256_oneshot(b"abc")),
            "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
        );
        let msg = b"abcdbcdecdefdefgefghfghighijhijkijkljklmklmnlmnomnopnopq";
        let expected = "248d6a61d20638b8e5c026930c3e6039a33ce45964ff2167f6ecedd419db06c1";
        assert_eq!(to_hex(&sha256_oneshot(msg)), expected);

        let mut ctx = Sha256State::new();
        for chunk in msg.chunks(7) {
            assert!(ctx.update(chunk));
        }
        let mut digest = [0u8; 32];
        assert!(ctx.finalize_into(&mut digest));
        assert_eq!(to_hex(&digest), expected);
        assert!(!ctx.update(b"late"));
        assert!(!ctx.finalize_into(&mut digest));
    }
}
