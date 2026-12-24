// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'create_announcement_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CreateAnnouncementBody _$CreateAnnouncementBodyFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['body', 'pinned', 'title'],
    requiredKeys: const ['body', 'title'],
    disallowNullValues: const ['body', 'pinned', 'title'],
  );
  return CreateAnnouncementBody(
    body: json['body'] as String,
    pinned: json['pinned'] as bool?,
    title: json['title'] as String,
  );
}

Map<String, dynamic> _$CreateAnnouncementBodyToJson(
  CreateAnnouncementBody instance,
) => <String, dynamic>{
  'body': instance.body,
  'pinned': ?instance.pinned,
  'title': instance.title,
};
