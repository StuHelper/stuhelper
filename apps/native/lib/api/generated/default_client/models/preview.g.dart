// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'preview.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Preview _$PreviewFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'attachments',
      'author_reveal_path',
      'author_reveal_permission',
      'body',
      'fields',
      'original_body',
      'proposed_body',
      'section',
      'short_code',
      'state',
      'title',
    ],
    requiredKeys: const ['body', 'short_code', 'state', 'title'],
    disallowNullValues: const [
      'author_reveal_path',
      'author_reveal_permission',
      'body',
      'original_body',
      'proposed_body',
      'section',
      'short_code',
      'state',
      'title',
    ],
  );
  return Preview(
    attachments: (json['attachments'] as List<dynamic>?)
        ?.map((e) => Attachment.fromJson(e as Map<String, dynamic>))
        .toList(),
    authorRevealPath: json['author_reveal_path'] as String?,
    authorRevealPermission: json['author_reveal_permission'] as String?,
    body: json['body'] as String,
    fields: (json['fields'] as List<dynamic>?)
        ?.map((e) => Field2.fromJson(e as Map<String, dynamic>))
        .toList(),
    originalBody: json['original_body'] as String?,
    proposedBody: json['proposed_body'] as String?,
    section: json['section'] == null
        ? null
        : ModerationSection.fromJson(json['section'] as Map<String, dynamic>),
    shortCode: json['short_code'] as String,
    state: json['state'] as String,
    title: json['title'] as String,
  );
}

Map<String, dynamic> _$PreviewToJson(Preview instance) => <String, dynamic>{
  'attachments': ?instance.attachments?.map((e) => e.toJson()).toList(),
  'author_reveal_path': ?instance.authorRevealPath,
  'author_reveal_permission': ?instance.authorRevealPermission,
  'body': instance.body,
  'fields': ?instance.fields?.map((e) => e.toJson()).toList(),
  'original_body': ?instance.originalBody,
  'proposed_body': ?instance.proposedBody,
  'section': ?instance.section?.toJson(),
  'short_code': instance.shortCode,
  'state': instance.state,
  'title': instance.title,
};
