// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'edit_post.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

EditPost _$EditPostFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'anonymous',
      'body',
      'expected_revision',
      'linked_id',
      'linked_kind',
      'media_asset_ids',
      'mutual_aid',
      'tags',
      'title',
    ],
    requiredKeys: const ['expected_revision'],
    disallowNullValues: const [
      'anonymous',
      'body',
      'expected_revision',
      'linked_id',
      'linked_kind',
      'mutual_aid',
      'title',
    ],
  );
  return EditPost(
    anonymous: json['anonymous'] as bool?,
    body: json['body'] as String?,
    expectedRevision: EditPost._read_expectedRevision(
      json['expected_revision'],
    ),
    linkedId: json['linked_id'] as String?,
    linkedKind: json['linked_kind'] as String?,
    mediaAssetIds: (json['media_asset_ids'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    mutualAid: json['mutual_aid'] == null
        ? null
        : MutualAidInput.fromJson(json['mutual_aid'] as Map<String, dynamic>),
    tags: (json['tags'] as List<dynamic>?)?.map((e) => e as String).toList(),
    title: json['title'] as String?,
  );
}

Map<String, dynamic> _$EditPostToJson(EditPost instance) => <String, dynamic>{
  'anonymous': ?instance.anonymous,
  'body': ?instance.body,
  'expected_revision': ?EditPost._write_expectedRevision(
    instance.expectedRevision,
  ),
  'linked_id': ?instance.linkedId,
  'linked_kind': ?instance.linkedKind,
  'media_asset_ids': ?instance.mediaAssetIds,
  'mutual_aid': ?instance.mutualAid?.toJson(),
  'tags': ?instance.tags,
  'title': ?instance.title,
};
