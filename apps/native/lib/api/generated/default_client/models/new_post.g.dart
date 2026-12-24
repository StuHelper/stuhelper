// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'new_post.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

NewPost _$NewPostFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'anonymous',
      'body',
      'campus_id',
      'channel',
      'linked_id',
      'linked_kind',
      'media_asset_ids',
      'mutual_aid',
      'tags',
      'title',
      'zone',
    ],
    requiredKeys: const ['body', 'channel', 'title', 'zone'],
    disallowNullValues: const [
      'anonymous',
      'body',
      'campus_id',
      'channel',
      'linked_id',
      'linked_kind',
      'mutual_aid',
      'title',
      'zone',
    ],
  );
  return NewPost(
    anonymous: json['anonymous'] as bool?,
    body: json['body'] as String,
    campusId: json['campus_id'] as String?,
    channel: NewPost._read_channel(json['channel']),
    linkedId: json['linked_id'] as String?,
    linkedKind: json['linked_kind'] as String?,
    mediaAssetIds: (json['media_asset_ids'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    mutualAid: json['mutual_aid'] == null
        ? null
        : MutualAid.fromJson(json['mutual_aid'] as Map<String, dynamic>),
    tags: (json['tags'] as List<dynamic>?)?.map((e) => e as String).toList(),
    title: json['title'] as String,
    zone: NewPost._read_zone(json['zone']),
  );
}

Map<String, dynamic> _$NewPostToJson(NewPost instance) => <String, dynamic>{
  'anonymous': ?instance.anonymous,
  'body': instance.body,
  'campus_id': ?instance.campusId,
  'channel': ?NewPost._write_channel(instance.channel),
  'linked_id': ?instance.linkedId,
  'linked_kind': ?instance.linkedKind,
  'media_asset_ids': ?instance.mediaAssetIds,
  'mutual_aid': ?instance.mutualAid?.toJson(),
  'tags': ?instance.tags,
  'title': instance.title,
  'zone': ?NewPost._write_zone(instance.zone),
};
