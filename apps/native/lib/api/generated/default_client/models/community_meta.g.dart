// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'community_meta.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CommunityMeta _$CommunityMetaFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'allow_anonymous',
      'extension_channels',
      'moderation_mode',
      'posts_enabled',
    ],
    requiredKeys: const [
      'allow_anonymous',
      'extension_channels',
      'moderation_mode',
      'posts_enabled',
    ],
    disallowNullValues: const [
      'allow_anonymous',
      'extension_channels',
      'moderation_mode',
      'posts_enabled',
    ],
  );
  return CommunityMeta(
    allowAnonymous: json['allow_anonymous'] as bool,
    extensionChannels: (json['extension_channels'] as List<dynamic>)
        .map((e) => CommunityChannelSpec.fromJson(e as Map<String, dynamic>))
        .toList(),
    moderationMode: CommunityMeta._read_moderationMode(json['moderation_mode']),
    postsEnabled: json['posts_enabled'] as bool,
  );
}

Map<String, dynamic> _$CommunityMetaToJson(CommunityMeta instance) =>
    <String, dynamic>{
      'allow_anonymous': instance.allowAnonymous,
      'extension_channels': instance.extensionChannels
          .map((e) => e.toJson())
          .toList(),
      'moderation_mode': ?CommunityMeta._write_moderationMode(
        instance.moderationMode,
      ),
      'posts_enabled': instance.postsEnabled,
    };
