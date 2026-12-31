import 'dart:io';
import 'dart:typed_data';

import 'package:file_picker/file_picker.dart';
import 'package:open_filex/open_filex.dart';

import '../api/generated/api.dart' show DeliveryPurpose;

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

// Created by the button callback. Navigation and disposal cancel both the
// pending HTTP request and any already-created file for this one invocation.
final class UserExport {
  UserExport({this.authorizeSave, this.runSystemPicker});
  final Future<bool> Function()? authorizeSave;
  final Future<void> Function(Future<void> Function())? runSystemPicker;
  bool _systemPicker = false;
  bool get inSystemPicker => _systemPicker;
  bool _claimed = false;
  bool _cancelled = false;
  bool get cancelled => _cancelled;
  bool get available => !_claimed && !_cancelled;
  void Function()? onCancelRequest;
  Future<void> Function()? _discard;

  Future<void> cancel() async {
    _cancelled = true;
    onCancelRequest?.call();
    await _discard?.call();
  }
}

// Only a user-requested ordinary document may leave memory. Never hand an
// arbitrary server-provided filename, URL, or moderation preview to the OS.
class TemporaryFiles {
  TemporaryFiles({this.launch = _openViewer, this.saveStream});
  final Future<void> Function(String, String, Stream<Uint8List>)? saveStream;
  final Future<void> Function(String path, String mime) launch;
  int get pending => _paths.length;
  static Future<void> _openViewer(String path, String mime) async {
    final result = await OpenFilex.open(path, type: mime);
    if (result.type != ResultType.done) throw const FormatException();
  }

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

  Future<void> open(
    Stream<Uint8List> stream,
    String mime, {
    required DeliveryPurpose purpose,
    required UserExport userAction,
  }) async {
    final ext = formats[mime];
    if (ext == null ||
        purpose != DeliveryPurpose.explicitExport ||
        !userAction.available) {
      throw const FormatException();
    }
    userAction._claimed = true;
    final generation = _generation;
    final dir = await Directory.systemTemp.createTemp('stuhelper-');
    final file = File('${dir.path}/document.$ext');
    track(file);
    userAction._discard = () => _remove(file);
    try {
      if (_generation != generation || userAction.cancelled) return;
      await stream.cast<List<int>>().pipe(file.openWrite());
      if (_generation != generation || userAction.cancelled) return;
      // Android ACTION_VIEW reports success at startActivity, before the
      // recipient opens the URI. Hand a one-shot stream to the system save
      // dialog instead. The open descriptor remains readable after unlink.
      final save = saveStream;
      if (save != null || Platform.isAndroid && launch == _openViewer) {
        final source = await file.open();
        try {
          await _remove(file);
          if (_generation != generation || userAction.cancelled) return;
          userAction._systemPicker = true;
          Stream<Uint8List> chunks() async* {
            final authorize = userAction.authorizeSave;
            if (userAction.cancelled ||
                authorize != null && !await authorize()) {
              throw StateError('Expired export');
            }
            userAction._systemPicker = false;
            final handoff = _generation;
            while (true) {
              final chunk = await source.read(64 << 10);
              if (userAction.cancelled || handoff != _generation) {
                throw StateError('Expired export');
              }
              if (chunk.isEmpty) break;
              yield chunk;
            }
          }

          Future<void> launchSave() => save != null
              ? save('document.$ext', mime, chunks())
              : FilePicker.saveFileFromStream(
                  fileName: 'document.$ext',
                  mimeType: mime,
                  data: chunks(),
                );
          if (userAction.runSystemPicker case final wrap?) {
            await wrap(launchSave);
          } else {
            await launchSave();
          }
        } finally {
          userAction._systemPicker = false;
          await source.close();
        }
      } else {
        await launch(file.path, mime);
      }
    } finally {
      userAction._discard = null;
      await _remove(file);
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
