// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'revision.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Revision _$RevisionFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['revision'],
    requiredKeys: const ['revision'],
    disallowNullValues: const ['revision'],
  );
  return Revision(revision: Revision._read_revision(json['revision']));
}

Map<String, dynamic> _$RevisionToJson(Revision instance) => <String, dynamic>{
  'revision': ?Revision._write_revision(instance.revision),
};
