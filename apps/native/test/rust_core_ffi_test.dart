import 'dart:convert';
import 'dart:io';
import 'dart:ffi' as ffi;
import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/rust_core_ffi.dart';
import 'package:stuhelper_native/core/wiki_index.dart';
import 'package:stuhelper_native/ffi/core_bindings.gen.dart' show CoreBindings;

String _hex(Uint8List bytes) =>
    bytes.map((b) => b.toRadixString(16).padLeft(2, '0')).join();

String? _locateCoreFfiLib() {
  final candidates = [
    Platform.environment['STUHELPER_CORE_FFI_LIB'],
    '../../target/release/libstuhelper_core_ffi.so',
    '../../target/debug/libstuhelper_core_ffi.so',
  ];
  for (final p in candidates) {
    if (p != null && p.isNotEmpty && File(p).existsSync()) return p;
  }
  return null;
}

class _RecordingBindings extends CoreBindings {
  _RecordingBindings(super.dynamicLibrary);

  final calls = <({int input, int capacity, int written, int code})>[];

  // The generated binding uses the C symbol name.
  @override
  // ignore: non_constant_identifier_names
  int sh_core_wiki_index_v1(
    ffi.Pointer<ffi.Uint8> input,
    int length,
    ffi.Pointer<ffi.Uint8> output,
    int capacity,
    ffi.Pointer<ffi.Uint32> written,
    ffi.Pointer<ShCancelToken> token,
  ) {
    final code = super.sh_core_wiki_index_v1(
      input,
      length,
      output,
      capacity,
      written,
      token,
    );
    calls.add((
      input: length,
      capacity: capacity,
      written: written.value,
      code: code,
    ));
    return code;
  }
}

void main() {
  final libPath = _locateCoreFfiLib();

  test('indexes 100 headings in a single real native call', () {
    final nodes = <WikiStructureNodeMeta>[
      const WikiStructureNodeMeta(index: 0, parentIndex: -1, type: 'document'),
    ];
    for (var i = 0; i < 100; i++) {
      final index = nodes.length;
      nodes.add(
        WikiStructureNodeMeta(
          index: index,
          parentIndex: 0,
          type: 'heading',
          level: 2,
          anchor: 'section-🌍-h$i',
        ),
      );
      nodes.add(
        WikiStructureNodeMeta(
          index: index + 1,
          parentIndex: index,
          type: 'text',
        ),
      );
    }
    final bindings = _RecordingBindings(ffi.DynamicLibrary.open(libPath!));
    final result = RustCoreFfi.fromBindings(bindings).indexWiki(nodes);
    expect(bindings.calls, [
      (input: 4014, capacity: 4006, written: 4006, code: shOk),
    ]);
    expect(result.blocks, hasLength(100));
    expect(result.headings, hasLength(100));
    expect(result.headings.last.anchor, 'section-🌍-h99');
  });

  test(
    'loads real libstuhelper_core_ffi.so and verifies SHA-256 & Wiki ABI',
    () {
      expect(
        libPath,
        isNotNull,
        reason: 'Run cargo build --release -p stuhelper-core-ffi first',
      );
      final core = RustCoreFfi.open(libPath);
      expect(core.abiVersion, shCoreExpectedAbiVersion);
      expect(core.capabilities, 3);

      // NIST SHA-256 oneshot + streaming parity
      const expected =
          'ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad';
      final oneshot = core.sha256Oneshot(
        Uint8List.fromList(utf8.encode('abc')),
      );
      expect(_hex(oneshot), expected);

      final streamed = core.sha256Stream([
        Uint8List.fromList(utf8.encode('a')),
        Uint8List.fromList(utf8.encode('bc')),
      ]);
      expect(_hex(streamed), expected);

      // Wiki Flat-AST indexing
      final index = core.indexWiki(const [
        WikiStructureNodeMeta(index: 0, parentIndex: -1, type: 'document'),
        WikiStructureNodeMeta(
          index: 1,
          parentIndex: 0,
          type: 'heading',
          level: 2,
          anchor: 'intro',
        ),
        WikiStructureNodeMeta(index: 2, parentIndex: 1, type: 'text'),
        WikiStructureNodeMeta(index: 3, parentIndex: 0, type: 'paragraph'),
        WikiStructureNodeMeta(index: 4, parentIndex: 3, type: 'text'),
      ]);
      expect(index.maxDepth, 2);
      expect(index.blocks.length, 2);
      expect(index.headings.single.anchor, 'intro');
      expect(index.headings.single.blockIndex, 0);

      // Depth > 64 rejected
      final deepNodes = <WikiStructureNodeMeta>[
        const WikiStructureNodeMeta(
          index: 0,
          parentIndex: -1,
          type: 'document',
        ),
        for (var i = 1; i <= 65; i++)
          WikiStructureNodeMeta(
            index: i,
            parentIndex: i - 1,
            type: 'blockquote',
          ),
      ];
      expect(
        () => core.indexWiki(deepNodes),
        throwsA(
          isA<RustCoreFfiException>().having(
            (e) => e.code,
            'code',
            shErrLimitExceeded,
          ),
        ),
      );

      // Atomic cancel token cancels indexing cleanly
      final token = core.createCancelToken();
      try {
        core.cancelToken(token);
        expect(
          () => core.indexWiki(const [
            WikiStructureNodeMeta(index: 0, parentIndex: -1, type: 'document'),
          ], cancelToken: token),
          throwsA(
            isA<RustCoreFfiException>().having(
              (e) => e.code,
              'code',
              shErrCancelled,
            ),
          ),
        );
      } finally {
        core.freeCancelToken(token);
      }
    },
  );

  test('Linux FFI matches every shared Wiki and SHA-256 vector', () {
    final core = RustCoreFfi.open(libPath);
    final vectors = jsonDecode(
      File('../../crates/stuhelper-core-rs/tests/wiki_vectors.json')
          .readAsStringSync(),
    ) as Map<String, dynamic>;
    final kinds = (vectors['kinds'] as List<dynamic>).cast<String>();
    for (final vector
        in (vectors['wiki'] as List<dynamic>).cast<Map<String, dynamic>>()) {
      final nodes = <WikiStructureNodeMeta>[
        const WikiStructureNodeMeta(
          index: 0,
          parentIndex: -1,
          type: 'document',
        ),
      ];
      for (final run
          in (vector['runs'] as List<dynamic>).cast<Map<String, dynamic>>()) {
        for (var i = 0; i < (run['count'] as int? ?? 1); i++) {
          nodes.add(
            WikiStructureNodeMeta(
              index: nodes.length,
              type: kinds[run['kind'] as int],
              parentIndex:
                  (run['parent'] as int) + i * (run['step'] as int? ?? 0),
              anchor: run['anchor'] as String? ?? '',
              level: run['level'] as int? ?? 0,
            ),
          );
        }
      }
      final name = vector['name'] as String;
      if (vector['error'] case final int error) {
        expect(() => indexWikiDart(nodes), throwsFormatException, reason: name);
        expect(
          () => core.indexWiki(nodes),
          throwsA(
            isA<RustCoreFfiException>().having((e) => e.code, 'code', error),
          ),
          reason: name,
        );
      } else {
        for (final idx in [core.indexWiki(nodes), indexWikiDart(nodes)]) {
          expect(
            {
              'depth': idx.maxDepth,
              'blocks': [
                for (final b in idx.blocks)
                  [b.rootNodeIndex, b.endNodeIndex, b.kind, b.level, b.flags],
              ],
              'headings': [
                for (final h in idx.headings)
                  [h.nodeIndex, h.blockIndex, h.level, h.anchor],
              ],
            },
            vector['expected'],
            reason: name,
          );
        }
      }
    }
    for (final vector
        in (vectors['sha256'] as List<dynamic>).cast<Map<String, dynamic>>()) {
      final chunks = (vector['chunks'] as List<dynamic>).cast<String>();
      expect(
        _hex(core.sha256Oneshot(utf8.encode(chunks.join()))),
        vector['hex'],
      );
      expect(_hex(core.sha256Stream(chunks.map(utf8.encode))), vector['hex']);
    }
    final anchor = 'Intro-Δ-العربية-🌍' * 64;
    expect(
      core
          .indexWiki([
            const WikiStructureNodeMeta(
              index: 0,
              parentIndex: -1,
              type: 'document',
            ),
            WikiStructureNodeMeta(
              index: 1,
              parentIndex: 0,
              type: 'heading',
              level: 2,
              anchor: anchor,
            ),
          ])
          .headings
          .single
          .anchor,
      anchor,
    );
  });

  test('release panic=abort ABI rejects invalid pointers, lengths and malformed UTF-8', () {
    final lib = ffi.DynamicLibrary.open(libPath!);
    final alloc = lib
        .lookupFunction<
          ffi.Pointer<ffi.Uint8> Function(ffi.Uint32),
          ffi.Pointer<ffi.Uint8> Function(int)
        >('sh_core_alloc');
    final free = lib
        .lookupFunction<
          ffi.Void Function(ffi.Pointer<ffi.Uint8>, ffi.Uint32),
          void Function(ffi.Pointer<ffi.Uint8>, int)
        >('sh_core_free');
    final wiki = lib
        .lookupFunction<
          ffi.Int32 Function(
            ffi.Pointer<ffi.Uint8>,
            ffi.Uint32,
            ffi.Pointer<ffi.Uint8>,
            ffi.Uint32,
            ffi.Pointer<ffi.Uint32>,
            ffi.Pointer<ShCancelToken>,
          ),
          int Function(
            ffi.Pointer<ffi.Uint8>,
            int,
            ffi.Pointer<ffi.Uint8>,
            int,
            ffi.Pointer<ffi.Uint32>,
            ffi.Pointer<ShCancelToken>,
          )
        >('sh_core_wiki_index_v1');
    final encoded = encodeWikiStructureBytes(const [
      WikiStructureNodeMeta(index: 0, parentIndex: -1, type: 'document'),
      WikiStructureNodeMeta(
        index: 1,
        parentIndex: 0,
        type: 'heading',
        anchor: 'x',
      ),
    ]);
    final input = alloc(encoded.length),
        out = alloc(64),
        len = alloc(4).cast<ffi.Uint32>();
    try {
      input.asTypedList(encoded.length).setAll(0, encoded);
      expect(wiki(ffi.nullptr, 1, out, 64, len, ffi.nullptr), shErrInvalidArg);
      expect(wiki(input, 0, out, 64, len, ffi.nullptr), shErrInvalidArg);
      expect(
        wiki(input, 0xffffffff, out, 64, len, ffi.nullptr),
        shErrLimitExceeded,
      );
      expect(
        wiki(input, encoded.length, out, 64, ffi.nullptr, ffi.nullptr),
        shErrInvalidArg,
      );
      expect(
        wiki(input, encoded.length, out, 1, len, ffi.nullptr),
        shErrBufferTooSmall,
      );
      expect(len.value, 41);
      input[encoded.length - 1] = 255;
      expect(
        wiki(input, encoded.length, out, 64, len, ffi.nullptr),
        shErrInvalidStructure,
      );
      RustCoreFfi.open(libPath).freeCancelToken(ffi.nullptr);
      free(ffi.nullptr, 64);
    } finally {
      free(input, encoded.length);
      free(out, 64);
      free(len.cast(), 4);
    }
  });
}
