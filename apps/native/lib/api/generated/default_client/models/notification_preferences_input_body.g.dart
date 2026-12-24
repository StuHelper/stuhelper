// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'notification_preferences_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

NotificationPreferencesInputBody _$NotificationPreferencesInputBodyFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['expected_revision', 'like_enabled', 'reply_enabled'],
    requiredKeys: const ['expected_revision', 'like_enabled', 'reply_enabled'],
    disallowNullValues: const [
      'expected_revision',
      'like_enabled',
      'reply_enabled',
    ],
  );
  return NotificationPreferencesInputBody(
    expectedRevision: NotificationPreferencesInputBody._read_expectedRevision(
      json['expected_revision'],
    ),
    likeEnabled: json['like_enabled'] as bool,
    replyEnabled: json['reply_enabled'] as bool,
  );
}

Map<String, dynamic> _$NotificationPreferencesInputBodyToJson(
  NotificationPreferencesInputBody instance,
) => <String, dynamic>{
  'expected_revision':
      ?NotificationPreferencesInputBody._write_expectedRevision(
        instance.expectedRevision,
      ),
  'like_enabled': instance.likeEnabled,
  'reply_enabled': instance.replyEnabled,
};
