import 'dart:convert';
import 'dart:ffi' as ffi;
import 'dart:io';
import 'dart:typed_data';

const int shCoreExpectedAbiVersion = 1;

const int shOk = 0;
const int shErrCancelled = 1;
const int shErrInvalidArg = 2;
const int shErrLimitExceeded = 3;
const int shErrBufferTooSmall = 4;
const int shErrInvalidStructure = 5;
const int shErrAbiMismatch = 6;
const int shErrInternal = 7;

final class ShCancelToken extends ffi.Opaque {}

final class ShSha256Ctx extends ffi.Opaque {}

class RustCoreFfiException implements Exception {
  const RustCoreFfiException(this.code, this.message);
  final int code;
  final String message;

  @override
  String toString() => 'RustCoreFfiException($code): $message';
}

class WikiStructureNodeMeta {
  const WikiStructureNodeMeta({
    required this.index,
    required this.parentIndex,
    required this.type,
    this.level = 0,
    this.anchor = '',
  });
  final int index;
  final int parentIndex;
  final String type;
  final int level;
  final String anchor;
}

class WikiBlockSlice {
  const WikiBlockSlice({
    required this.rootNodeIndex,
    required this.endNodeIndex,
    required this.kind,
    required this.level,
    required this.flags,
  });
  final int rootNodeIndex;
  final int endNodeIndex;
  final int kind;
  final int level;
  final int flags;
}

class WikiHeadingIndexEntry {
  const WikiHeadingIndexEntry({
    required this.nodeIndex,
    required this.blockIndex,
    required this.level,
    required this.anchor,
  });
  final int nodeIndex;
  final int blockIndex;
  final int level;
  final String anchor;
}

class WikiStructureIndex {
  const WikiStructureIndex({
    required this.maxDepth,
    required this.blocks,
    required this.headings,
  });
  final int maxDepth;
  final List<WikiBlockSlice> blocks;
  final List<WikiHeadingIndexEntry> headings;
}

const Map<String, int> wikiNodeKinds = {
  'document': 0,
  'heading': 1,
  'paragraph': 2,
  'blockquote': 3,
  'list': 4,
  'list_item': 5,
  'code_block': 6,
  'rule': 7,
  'table': 8,
  'table_header': 9,
  'table_row': 10,
  'table_cell': 11,
  'text': 12,
  'strong': 13,
  'emphasis': 14,
  'strikethrough': 15,
  'code': 16,
  'link': 17,
  'wiki_link': 18,
  'image': 19,
  'task': 20,
  'line_break': 21,
};

Uint8List encodeWikiStructureBytes(List<WikiStructureNodeMeta> nodes) {
  final encodedAnchors = <Uint8List>[];
  var totalBytes = 12;
  for (final n in nodes) {
    final anchorBytes = n.anchor.isEmpty
        ? Uint8List(0)
        : Uint8List.fromList(utf8.encode(n.anchor));
    if (anchorBytes.length > 0xffff ||
        totalBytes + 12 + anchorBytes.length > 4 * 1024 * 1024) {
      throw const RustCoreFfiException(
        shErrLimitExceeded,
        'SHWK input too large',
      );
    }
    if (n.index != n.index.toUnsigned(32) ||
        n.parentIndex != n.parentIndex.toSigned(32)) {
      throw const RustCoreFfiException(
        shErrInvalidStructure,
        'Invalid SHWK field',
      );
    }
    encodedAnchors.add(anchorBytes);
    totalBytes += 12 + anchorBytes.length;
  }
  final out = Uint8List(totalBytes);
  final view = ByteData.sublistView(out);
  out[0] = 0x53; // S
  out[1] = 0x48; // H
  out[2] = 0x57; // W
  out[3] = 0x4b; // K
  view.setUint16(4, 1, Endian.little);
  view.setUint16(6, 0, Endian.little);
  view.setUint32(8, nodes.length, Endian.little);

  var off = 12;
  for (var i = 0; i < nodes.length; i++) {
    final n = nodes[i];
    final anchorBytes = encodedAnchors[i];
    view.setUint32(off, n.index, Endian.little);
    view.setInt32(off + 4, n.parentIndex, Endian.little);
    out[off + 8] = wikiNodeKinds[n.type] ?? 255;
    out[off + 9] = n.level.clamp(0, 255);
    view.setUint16(off + 10, anchorBytes.length, Endian.little);
    off += 12;
    if (anchorBytes.isNotEmpty) {
      out.setRange(off, off + anchorBytes.length, anchorBytes);
      off += anchorBytes.length;
    }
  }
  return out;
}

WikiStructureIndex decodeWikiIndexBytes(Uint8List bytes) {
  if (bytes.length < 16 ||
      bytes[0] != 0x53 ||
      bytes[1] != 0x48 ||
      bytes[2] != 0x57 ||
      bytes[3] != 0x49) {
    throw const FormatException('Invalid SHWI header');
  }
  final view = ByteData.sublistView(bytes);
  final version = view.getUint16(4, Endian.little);
  if (version != 1) throw FormatException('Unsupported SHWI version $version');
  final maxDepth = view.getUint16(6, Endian.little);
  final blockCount = view.getUint32(8, Endian.little);
  final headingCount = view.getUint32(12, Endian.little);

  var off = 16;
  final blocks = <WikiBlockSlice>[];
  for (var i = 0; i < blockCount; i++) {
    blocks.add(
      WikiBlockSlice(
        rootNodeIndex: view.getUint32(off, Endian.little),
        endNodeIndex: view.getUint32(off + 4, Endian.little),
        kind: bytes[off + 8],
        level: bytes[off + 9],
        flags: view.getUint16(off + 10, Endian.little),
      ),
    );
    off += 12;
  }

  final headings = <WikiHeadingIndexEntry>[];
  for (var i = 0; i < headingCount; i++) {
    final nodeIndex = view.getUint32(off, Endian.little);
    final blockIndex = view.getUint32(off + 4, Endian.little);
    final level = bytes[off + 8];
    final anchorLen = view.getUint16(off + 10, Endian.little);
    off += 12;
    final anchor = utf8.decode(bytes.sublist(off, off + anchorLen));
    off += anchorLen;
    headings.add(
      WikiHeadingIndexEntry(
        nodeIndex: nodeIndex,
        blockIndex: blockIndex,
        level: level,
        anchor: anchor,
      ),
    );
  }
  return WikiStructureIndex(
    maxDepth: maxDepth,
    blocks: blocks,
    headings: headings,
  );
}

typedef _AbiVersionNative = ffi.Uint32 Function();
typedef _AbiVersionDart = int Function();
typedef _CapabilitiesNative = ffi.Uint64 Function();
typedef _CapabilitiesDart = int Function();
typedef _AllocNative = ffi.Pointer<ffi.Uint8> Function(ffi.Uint32);
typedef _AllocDart = ffi.Pointer<ffi.Uint8> Function(int);
typedef _FreeNative = ffi.Void Function(ffi.Pointer<ffi.Uint8>, ffi.Uint32);
typedef _FreeDart = void Function(ffi.Pointer<ffi.Uint8>, int);
typedef _CancelNewNative = ffi.Pointer<ShCancelToken> Function();
typedef _CancelNewDart = ffi.Pointer<ShCancelToken> Function();
typedef _CancelVoidNative = ffi.Void Function(ffi.Pointer<ShCancelToken>);
typedef _CancelVoidDart = void Function(ffi.Pointer<ShCancelToken>);
typedef _WikiIndexNative = ffi.Int32 Function(
  ffi.Pointer<ffi.Uint8>,
  ffi.Uint32,
  ffi.Pointer<ffi.Uint8>,
  ffi.Uint32,
  ffi.Pointer<ffi.Uint32>,
  ffi.Pointer<ShCancelToken>,
);
typedef _WikiIndexDart = int Function(
  ffi.Pointer<ffi.Uint8>,
  int,
  ffi.Pointer<ffi.Uint8>,
  int,
  ffi.Pointer<ffi.Uint32>,
  ffi.Pointer<ShCancelToken>,
);
typedef _Sha256OneshotNative = ffi.Int32 Function(
  ffi.Pointer<ffi.Uint8>,
  ffi.Uint32,
  ffi.Pointer<ffi.Uint8>,
  ffi.Uint32,
);
typedef _Sha256OneshotDart = int Function(
  ffi.Pointer<ffi.Uint8>,
  int,
  ffi.Pointer<ffi.Uint8>,
  int,
);
typedef _Sha256InitNative = ffi.Pointer<ShSha256Ctx> Function();
typedef _Sha256InitDart = ffi.Pointer<ShSha256Ctx> Function();
typedef _Sha256UpdateNative = ffi.Int32 Function(
  ffi.Pointer<ShSha256Ctx>,
  ffi.Pointer<ffi.Uint8>,
  ffi.Uint32,
);
typedef _Sha256UpdateDart = int Function(
  ffi.Pointer<ShSha256Ctx>,
  ffi.Pointer<ffi.Uint8>,
  int,
);
typedef _Sha256FinalizeNative = ffi.Int32 Function(
  ffi.Pointer<ShSha256Ctx>,
  ffi.Pointer<ffi.Uint8>,
  ffi.Uint32,
);
typedef _Sha256FinalizeDart = int Function(
  ffi.Pointer<ShSha256Ctx>,
  ffi.Pointer<ffi.Uint8>,
  int,
);
typedef _Sha256FreeNative = ffi.Void Function(ffi.Pointer<ShSha256Ctx>);
typedef _Sha256FreeDart = void Function(ffi.Pointer<ShSha256Ctx>);

/// Thin versioned `dart:ffi` binding to `stuhelper-core-ffi` (`sh_core_*`).
/// Compute and blocking calls must retain Dart safepoints.
class RustCoreFfi {
  RustCoreFfi._(ffi.DynamicLibrary lib)
    : _abiVersion = lib.lookupFunction<_AbiVersionNative, _AbiVersionDart>(
        'sh_core_abi_version',
      ),
      _capabilities = lib
          .lookupFunction<_CapabilitiesNative, _CapabilitiesDart>(
            'sh_core_capabilities',
          ),
      _alloc = lib.lookupFunction<_AllocNative, _AllocDart>('sh_core_alloc'),
      _free = lib.lookupFunction<_FreeNative, _FreeDart>('sh_core_free'),
      _cancelNew = lib.lookupFunction<_CancelNewNative, _CancelNewDart>(
        'sh_core_cancel_token_new',
      ),
      _cancelSignal = lib.lookupFunction<_CancelVoidNative, _CancelVoidDart>(
        'sh_core_cancel_token_cancel',
      ),
      _cancelFree = lib.lookupFunction<_CancelVoidNative, _CancelVoidDart>(
        'sh_core_cancel_token_free',
      ),
      _wikiIndex = lib.lookupFunction<_WikiIndexNative, _WikiIndexDart>(
        'sh_core_wiki_index_v1',
      ),
      _sha256Oneshot = lib
          .lookupFunction<_Sha256OneshotNative, _Sha256OneshotDart>(
            'sh_core_sha256_oneshot',
          ),
      _sha256Init = lib.lookupFunction<_Sha256InitNative, _Sha256InitDart>(
        'sh_core_sha256_stream_init',
      ),
      _sha256Update = lib
          .lookupFunction<_Sha256UpdateNative, _Sha256UpdateDart>(
            'sh_core_sha256_stream_update',
          ),
      _sha256Finalize = lib
          .lookupFunction<_Sha256FinalizeNative, _Sha256FinalizeDart>(
            'sh_core_sha256_stream_finalize',
          ),
      _sha256Free = lib.lookupFunction<_Sha256FreeNative, _Sha256FreeDart>(
        'sh_core_sha256_stream_free',
      ) {
    final ver = _abiVersion();
    if (ver != shCoreExpectedAbiVersion) {
      throw RustCoreFfiException(
        shErrAbiMismatch,
        'Expected ABI v$shCoreExpectedAbiVersion, got v$ver',
      );
    }
  }

  factory RustCoreFfi.open([String? libraryPath]) {
    final resolved =
        libraryPath ?? Platform.environment['STUHELPER_CORE_FFI_LIB'];
    if (resolved != null && resolved.isNotEmpty) {
      return RustCoreFfi._(ffi.DynamicLibrary.open(resolved));
    }
    if (Platform.isIOS) {
      return RustCoreFfi._(ffi.DynamicLibrary.process());
    }
    if (Platform.isMacOS) {
      return RustCoreFfi._(
        ffi.DynamicLibrary.open('libstuhelper_core_ffi.dylib'),
      );
    }
    return RustCoreFfi._(ffi.DynamicLibrary.open('libstuhelper_core_ffi.so'));
  }

  final _AbiVersionDart _abiVersion;
  final _CapabilitiesDart _capabilities;
  final _AllocDart _alloc;
  final _FreeDart _free;
  final _CancelNewDart _cancelNew;
  final _CancelVoidDart _cancelSignal;
  final _CancelVoidDart _cancelFree;
  final _WikiIndexDart _wikiIndex;
  final _Sha256OneshotDart _sha256Oneshot;
  final _Sha256InitDart _sha256Init;
  final _Sha256UpdateDart _sha256Update;
  final _Sha256FinalizeDart _sha256Finalize;
  final _Sha256FreeDart _sha256Free;

  int get abiVersion => _abiVersion();
  int get capabilities => _capabilities();

  ffi.Pointer<ShCancelToken> createCancelToken() {
    final token = _cancelNew();
    if (token == ffi.nullptr) {
      throw const RustCoreFfiException(
        shErrInternal,
        'cancel token alloc failed',
      );
    }
    return token;
  }

  void cancelToken(ffi.Pointer<ShCancelToken> token) => _cancelSignal(token);
  void freeCancelToken(ffi.Pointer<ShCancelToken> token) => _cancelFree(token);

  Uint8List sha256Oneshot(Uint8List input) {
    ffi.Pointer<ffi.Uint8> inPtr = ffi.nullptr;
    ffi.Pointer<ffi.Uint8> outPtr = ffi.nullptr;
    try {
      if (input.isNotEmpty) {
        inPtr = _alloc(input.length);
        if (inPtr == ffi.nullptr) {
          throw const RustCoreFfiException(shErrLimitExceeded, 'alloc failed');
        }
        inPtr.asTypedList(input.length).setAll(0, input);
      }
      outPtr = _alloc(32);
      if (outPtr == ffi.nullptr) {
        throw const RustCoreFfiException(shErrInternal, 'out alloc failed');
      }
      final rc = _sha256Oneshot(inPtr, input.length, outPtr, 32);
      if (rc != shOk) {
        throw RustCoreFfiException(rc, 'sh_core_sha256_oneshot failed');
      }
      return Uint8List.fromList(outPtr.asTypedList(32));
    } finally {
      if (outPtr != ffi.nullptr) _free(outPtr, 32);
      if (inPtr != ffi.nullptr) _free(inPtr, input.length);
    }
  }

  Uint8List sha256Stream(Iterable<Uint8List> chunks) {
    final ctx = _sha256Init();
    if (ctx == ffi.nullptr) {
      throw const RustCoreFfiException(
        shErrInternal,
        'sha256 stream init failed',
      );
    }
    ffi.Pointer<ffi.Uint8> outPtr = ffi.nullptr;
    try {
      for (final chunk in chunks) {
        if (chunk.isEmpty) continue;
        final chunkPtr = _alloc(chunk.length);
        if (chunkPtr == ffi.nullptr) {
          throw const RustCoreFfiException(
            shErrLimitExceeded,
            'chunk alloc failed',
          );
        }
        try {
          chunkPtr.asTypedList(chunk.length).setAll(0, chunk);
          final rc = _sha256Update(ctx, chunkPtr, chunk.length);
          if (rc != shOk) {
            throw RustCoreFfiException(
              rc,
              'sh_core_sha256_stream_update failed',
            );
          }
        } finally {
          _free(chunkPtr, chunk.length);
        }
      }
      outPtr = _alloc(32);
      if (outPtr == ffi.nullptr) {
        throw const RustCoreFfiException(shErrInternal, 'out alloc failed');
      }
      final rc = _sha256Finalize(ctx, outPtr, 32);
      if (rc != shOk) {
        throw RustCoreFfiException(rc, 'sh_core_sha256_stream_finalize failed');
      }
      return Uint8List.fromList(outPtr.asTypedList(32));
    } finally {
      if (outPtr != ffi.nullptr) _free(outPtr, 32);
      _sha256Free(ctx);
    }
  }

  WikiStructureIndex indexWiki(
    List<WikiStructureNodeMeta> nodes, {
    ffi.Pointer<ShCancelToken>? cancelToken,
  }) {
    final encoded = encodeWikiStructureBytes(nodes);
    ffi.Pointer<ffi.Uint8> inPtr = ffi.nullptr;
    ffi.Pointer<ffi.Uint8> outLenBytes = ffi.nullptr;
    ffi.Pointer<ffi.Uint8> outPtr = ffi.nullptr;
    var outCap = (nodes.length * 16).clamp(256, 4 * 1024 * 1024);
    try {
      inPtr = _alloc(encoded.length);
      if (inPtr == ffi.nullptr) {
        throw const RustCoreFfiException(shErrLimitExceeded, 'in alloc failed');
      }
      inPtr.asTypedList(encoded.length).setAll(0, encoded);
      outLenBytes = _alloc(4);
      outPtr = _alloc(outCap);
      if (outLenBytes == ffi.nullptr || outPtr == ffi.nullptr) {
        throw const RustCoreFfiException(shErrInternal, 'out alloc failed');
      }
      final outLenPtr = outLenBytes.cast<ffi.Uint32>();
      final tokenPtr = cancelToken ?? ffi.nullptr;

      var rc = _wikiIndex(
        inPtr,
        encoded.length,
        outPtr,
        outCap,
        outLenPtr,
        tokenPtr,
      );
      if (rc == shErrBufferTooSmall) {
        final needed = outLenPtr.value;
        if (needed <= outCap || needed > 4 * 1024 * 1024) {
          throw const RustCoreFfiException(
            shErrInternal,
            'Invalid SHWI capacity',
          );
        }
        _free(outPtr, outCap);
        outPtr = ffi.nullptr;
        outCap = needed;
        outPtr = _alloc(outCap);
        if (outPtr == ffi.nullptr) {
          throw const RustCoreFfiException(
            shErrLimitExceeded,
            'realloc failed',
          );
        }
        rc = _wikiIndex(
          inPtr,
          encoded.length,
          outPtr,
          outCap,
          outLenPtr,
          tokenPtr,
        );
      }
      if (rc != shOk) {
        throw RustCoreFfiException(rc, 'sh_core_wiki_index_v1 failed');
      }
      final actualLen = outLenPtr.value;
      if (actualLen > outCap) {
        throw const RustCoreFfiException(
          shErrInternal,
          'Invalid SHWI output length',
        );
      }
      return decodeWikiIndexBytes(outPtr.asTypedList(actualLen));
    } finally {
      encoded.fillRange(0, encoded.length, 0);
      if (outPtr != ffi.nullptr) _free(outPtr, outCap);
      if (outLenBytes != ffi.nullptr) _free(outLenBytes, 4);
      if (inPtr != ffi.nullptr) _free(inPtr, encoded.length);
    }
  }
}
