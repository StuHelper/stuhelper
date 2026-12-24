// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'problem.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Problem _$ProblemFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['code', 'detail', 'status', 'title', 'type'],
    requiredKeys: const ['code', 'detail', 'status', 'title', 'type'],
    disallowNullValues: const ['code', 'detail', 'status', 'title', 'type'],
  );
  return Problem(
    code: json['code'] as String,
    detail: json['detail'] as String,
    status: Problem._read_status(json['status']),
    title: json['title'] as String,
    type: json['type'] as String,
  );
}

Map<String, dynamic> _$ProblemToJson(Problem instance) => <String, dynamic>{
  'code': instance.code,
  'detail': instance.detail,
  'status': ?Problem._write_status(instance.status),
  'title': instance.title,
  'type': instance.type,
};
