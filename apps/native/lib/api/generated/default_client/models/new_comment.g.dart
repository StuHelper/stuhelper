// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'new_comment.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

NewComment _$NewCommentFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['anonymous', 'body', 'parent_id'],
    requiredKeys: const ['body'],
    disallowNullValues: const ['anonymous', 'body', 'parent_id'],
  );
  return NewComment(
    anonymous: json['anonymous'] as bool?,
    body: json['body'] as String,
    parentId: json['parent_id'] as String?,
  );
}

Map<String, dynamic> _$NewCommentToJson(NewComment instance) =>
    <String, dynamic>{
      'anonymous': ?instance.anonymous,
      'body': instance.body,
      'parent_id': ?instance.parentId,
    };
