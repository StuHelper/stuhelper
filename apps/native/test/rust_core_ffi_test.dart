import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/rust_core_ffi.dart';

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

void main() {
  final libPath = _locateCoreFfiLib();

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

  test('real host ABI matches the Wiki boundary vectors and rejects closed subtrees', () {
    final core = RustCoreFfi.open(libPath);
    const root = WikiStructureNodeMeta(
      index: 0,
      parentIndex: -1,
      type: 'document',
    );
    final limit = throwsA(
      isA<RustCoreFfiException>().having(
        (e) => e.code,
        'code',
        shErrLimitExceeded,
      ),
    );
    final wide = [
      root,
      for (int i = 1; i < 20000; i++)
        WikiStructureNodeMeta(index: i, parentIndex: 0, type: 'rule'),
    ];
    expect(core.indexWiki(wide).blocks, hasLength(19999));
    wide.add(
      const WikiStructureNodeMeta(index: 20000, parentIndex: 0, type: 'rule'),
    );
    expect(() => core.indexWiki(wide), limit);
    final deep = [
      root,
      for (int i = 1; i <= 64; i++)
        WikiStructureNodeMeta(index: i, parentIndex: i - 1, type: 'blockquote'),
    ];
    expect(core.indexWiki(deep).maxDepth, 64);
    final table = [
      root,
      const WikiStructureNodeMeta(index: 1, parentIndex: 0, type: 'table'),
    ];
    for (var row = 0; row < 100; row++) {
      final index = table.length;
      table.add(
        WikiStructureNodeMeta(index: index, parentIndex: 1, type: 'table_row'),
      );
      for (var i = 0; i < (row == 0 ? 200 : 1); i++) {
        table.add(
          WikiStructureNodeMeta(
            index: table.length,
            parentIndex: index,
            type: 'table_cell',
          ),
        );
      }
    }
    expect(core.indexWiki(table).blocks, hasLength(1));
    table.add(
      WikiStructureNodeMeta(
        index: table.length,
        parentIndex: 1,
        type: 'table_row',
      ),
    );
    expect(() => core.indexWiki(table), limit);
    expect(
      () => core.indexWiki(const [
        root,
        WikiStructureNodeMeta(index: 1, parentIndex: 0, type: 'blockquote'),
        WikiStructureNodeMeta(index: 2, parentIndex: 0, type: 'blockquote'),
        WikiStructureNodeMeta(index: 3, parentIndex: 1, type: 'paragraph'),
      ]),
      throwsA(
        isA<RustCoreFfiException>().having(
          (e) => e.code,
          'code',
          shErrInvalidStructure,
        ),
      ),
    );
    final anchor = 'Intro-Δ-العربية-🌍' * 64;
    final index = core.indexWiki([
      root,
      WikiStructureNodeMeta(
        index: 1,
        parentIndex: 0,
        type: 'heading',
        level: 2,
        anchor: anchor,
      ),
    ]);
    expect(index.headings.single.anchor, anchor);
  });
}
