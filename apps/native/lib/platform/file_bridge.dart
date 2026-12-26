import 'dart:io';
import 'dart:typed_data';

import 'package:file_picker/file_picker.dart';
import 'package:open_filex/open_filex.dart';

typedef PickedFile = ({String name, int size, Stream<Uint8List> bytes});

abstract interface class FilePickerPort {
  Future<PickedFile?> pick({bool image = false});
}

class SystemPicker implements FilePickerPort {
  @override
  Future<PickedFile?> pick({bool image = false}) async {
    final file = await FilePicker.pickFile(
      type: image ? FileType.image : FileType.any,
    );
    if (file == null) return null;
    final size = await file.length();
    if (size == null || size <= 0) throw const FormatException();
    return (name: file.name, size: size, bytes: file.readAsByteStream());
  }
}

// Only a user-requested ordinary document may leave memory. Never hand an
// arbitrary server-provided filename, URL, or moderation preview to the OS.
class TemporaryFiles {
  final _paths = <File>{};
  int _generation = 0;
  static const formats = {
    'application/zip': 'zip',
    'application/json': 'json',
    'application/pdf': 'pdf',
    'application/msword': 'doc',
    'application/vnd.ms-excel': 'xls',
    'application/vnd.ms-powerpoint': 'ppt',
    'application/vnd.openxmlformats-officedocument.wordprocessingml.document':
        'docx',
    'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet': 'xlsx',
    'application/vnd.openxmlformats-officedocument.presentationml.presentation':
        'pptx',
    'image/png': 'png',
    'image/jpeg': 'jpg',
    'image/gif': 'gif',
    'image/webp': 'webp',
    'text/plain': 'txt',
    'text/markdown': 'md',
    'text/calendar': 'ics',
  };

  Future<void> open(Stream<Uint8List> stream, String mime) async {
    final ext = formats[mime];
    if (ext == null) throw const FormatException();
    final generation = _generation;
    final dir = await Directory.systemTemp.createTemp('stuhelper-');
    final file = File('${dir.path}/document.$ext');
    track(file);
    try {
      if (_generation != generation) return;
      await stream.cast<List<int>>().pipe(file.openWrite());
      if (_generation != generation) return;
      final result = await OpenFilex.open(file.path, type: mime);
      if (result.type != ResultType.done) throw const FormatException();
    } catch (_) {
      await _remove(file);
      rethrow;
    } finally {
      if (_generation != generation) await _remove(file);
    }
  }

  void track(File file) => _paths.add(file);

  Future<void> _remove(File file) async {
    try {
      if (await file.exists()) await file.delete();
      if (file.parent.path.split('/').last.startsWith('stuhelper-') &&
          await file.parent.exists()) {
        await file.parent.delete();
      }
      _paths.remove(file);
    } on FileSystemException {
      // Keep tracked for a retry when an external viewer releases the file.
    }
  }

  Future<void> clear() async {
    _generation++;
    await Future.wait(_paths.toList().map(_remove));
  }
}
