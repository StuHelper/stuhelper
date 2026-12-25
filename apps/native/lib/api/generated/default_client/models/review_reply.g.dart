// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'review_reply.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ReviewReply _$ReviewReplyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['body', 'parent_id', 'signed', 'teacher_reply'],
    requiredKeys: const ['body'],
    disallowNullValues: const ['body', 'parent_id', 'signed', 'teacher_reply'],
  );
  return ReviewReply(
    body: json['body'] as String,
    parentId: json['parent_id'] as String?,
    signed: json['signed'] as bool?,
    teacherReply: json['teacher_reply'] as bool?,
  );
}

Map<String, dynamic> _$ReviewReplyToJson(ReviewReply instance) =>
    <String, dynamic>{
      'body': instance.body,
      'parent_id': ?instance.parentId,
      'signed': ?instance.signed,
      'teacher_reply': ?instance.teacherReply,
    };
