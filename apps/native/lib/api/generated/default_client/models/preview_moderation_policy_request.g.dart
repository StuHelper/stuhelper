// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'preview_moderation_policy_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PreviewModerationPolicyRequest _$PreviewModerationPolicyRequestFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['body', 'content_kind', 'title'],
    requiredKeys: const ['body', 'content_kind'],
    disallowNullValues: const ['body', 'content_kind', 'title'],
  );
  return PreviewModerationPolicyRequest(
    body: json['body'] as String,
    contentKind: json['content_kind'] as String,
    title: json['title'] as String?,
  );
}

Map<String, dynamic> _$PreviewModerationPolicyRequestToJson(
  PreviewModerationPolicyRequest instance,
) => <String, dynamic>{
  'body': instance.body,
  'content_kind': instance.contentKind,
  'title': ?instance.title,
};
