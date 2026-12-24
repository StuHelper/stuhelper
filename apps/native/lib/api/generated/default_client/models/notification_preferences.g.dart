// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'notification_preferences.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

NotificationPreferences _$NotificationPreferencesFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['like_enabled', 'reply_enabled', 'revision'],
    requiredKeys: const ['like_enabled', 'reply_enabled', 'revision'],
    disallowNullValues: const ['like_enabled', 'reply_enabled', 'revision'],
  );
  return NotificationPreferences(
    likeEnabled: json['like_enabled'] as bool,
    replyEnabled: json['reply_enabled'] as bool,
    revision: NotificationPreferences._read_revision(json['revision']),
  );
}

Map<String, dynamic> _$NotificationPreferencesToJson(
  NotificationPreferences instance,
) => <String, dynamic>{
  'like_enabled': instance.likeEnabled,
  'reply_enabled': instance.replyEnabled,
  'revision': ?NotificationPreferences._write_revision(instance.revision),
};
