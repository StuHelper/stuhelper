import 'dart:io';

import 'package:path_provider/path_provider.dart';

abstract interface class SchoolStore {
  Future<String?> read(String principal);
  Future<void> write(String principal, String school);
}

class LocalSchoolStore implements SchoolStore {
  const LocalSchoolStore();

  Future<File> _file(String principal) async {
    final dir = await getApplicationSupportDirectory();
    return File('${dir.path}/school-${Uri.encodeComponent(principal)}');
  }

  @override
  Future<String?> read(String principal) async {
    final file = await _file(principal);
    return await file.exists() ? file.readAsString() : null;
  }

  @override
  Future<void> write(String principal, String school) async {
    await (await _file(principal)).writeAsString(school);
  }
}
