// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'review_append.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ReviewAppend _$ReviewAppendFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['body', 'created_at', 'id', 'state'],
    requiredKeys: const ['body', 'created_at', 'id', 'state'],
    disallowNullValues: const ['body', 'created_at', 'id', 'state'],
  );
  return ReviewAppend(
    body: json['body'] as String,
    createdAt: ReviewAppend._read_createdAt(json['created_at']),
    id: json['id'] as String,
    state: ReviewAppend._read_state(json['state']),
  );
}

Map<String, dynamic> _$ReviewAppendToJson(ReviewAppend instance) =>
    <String, dynamic>{
      'body': instance.body,
      'created_at': ?ReviewAppend._write_createdAt(instance.createdAt),
      'id': instance.id,
      'state': ?ReviewAppend._write_state(instance.state),
    };
