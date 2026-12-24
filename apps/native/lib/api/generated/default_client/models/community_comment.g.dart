// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'community_comment.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CommunityComment _$CommunityCommentFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'anonymous',
      'anonymous_label',
      'author',
      'body',
      'campus',
      'created_at',
      'id',
      'is_post_author',
      'mine',
      'parent_id',
      'post_id',
      'published_at',
      'revision',
      'school',
      'short_code',
      'state',
      'updated_at',
    ],
    requiredKeys: const [
      'anonymous',
      'author',
      'body',
      'campus',
      'created_at',
      'id',
      'is_post_author',
      'mine',
      'post_id',
      'revision',
      'school',
      'short_code',
      'state',
      'updated_at',
    ],
    disallowNullValues: const [
      'anonymous',
      'anonymous_label',
      'body',
      'campus',
      'created_at',
      'id',
      'is_post_author',
      'mine',
      'parent_id',
      'post_id',
      'published_at',
      'revision',
      'school',
      'short_code',
      'state',
      'updated_at',
    ],
  );
  return CommunityComment(
    anonymous: json['anonymous'] as bool,
    anonymousLabel: json['anonymous_label'] as String?,
    author: json['author'] == null
        ? null
        : CommunityAuthor.fromJson(json['author'] as Map<String, dynamic>),
    body: json['body'] as String,
    campus: json['campus'] as String,
    createdAt: CommunityComment._read_createdAt(json['created_at']),
    id: json['id'] as String,
    isPostAuthor: json['is_post_author'] as bool,
    mine: json['mine'] as bool,
    parentId: json['parent_id'] as String?,
    postId: json['post_id'] as String,
    publishedAt: CommunityComment._read_publishedAt(json['published_at']),
    revision: CommunityComment._read_revision(json['revision']),
    school: json['school'] as String,
    shortCode: json['short_code'] as String,
    state: CommunityComment._read_state(json['state']),
    updatedAt: CommunityComment._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$CommunityCommentToJson(
  CommunityComment instance,
) => <String, dynamic>{
  'anonymous': instance.anonymous,
  'anonymous_label': ?instance.anonymousLabel,
  'author': instance.author?.toJson(),
  'body': instance.body,
  'campus': instance.campus,
  'created_at': ?CommunityComment._write_createdAt(instance.createdAt),
  'id': instance.id,
  'is_post_author': instance.isPostAuthor,
  'mine': instance.mine,
  'parent_id': ?instance.parentId,
  'post_id': instance.postId,
  'published_at': ?CommunityComment._write_publishedAt(instance.publishedAt),
  'revision': ?CommunityComment._write_revision(instance.revision),
  'school': instance.school,
  'short_code': instance.shortCode,
  'state': ?CommunityComment._write_state(instance.state),
  'updated_at': ?CommunityComment._write_updatedAt(instance.updatedAt),
};
