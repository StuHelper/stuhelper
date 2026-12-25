// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'community_post.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CommunityPostObject _$CommunityPostObjectFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'anonymous',
      'anonymous_label',
      'author',
      'body',
      'campus',
      'channel',
      'comment_count',
      'created_at',
      'id',
      'images',
      'like_count',
      'liked',
      'linked_card',
      'linked_id',
      'linked_kind',
      'linked_short_code',
      'linked_title',
      'locked',
      'mine',
      'mutual_aid',
      'pinned',
      'published_at',
      'revision',
      'school',
      'short_code',
      'state',
      'tags',
      'title',
      'unavailable_reason',
      'updated_at',
      'zone',
    ],
    requiredKeys: const [
      'anonymous',
      'author',
      'body',
      'campus',
      'channel',
      'comment_count',
      'created_at',
      'id',
      'images',
      'like_count',
      'liked',
      'locked',
      'mine',
      'pinned',
      'revision',
      'school',
      'short_code',
      'state',
      'tags',
      'title',
      'updated_at',
      'zone',
    ],
    disallowNullValues: const [
      'anonymous',
      'anonymous_label',
      'body',
      'campus',
      'channel',
      'comment_count',
      'created_at',
      'id',
      'images',
      'like_count',
      'liked',
      'linked_card',
      'linked_id',
      'linked_kind',
      'linked_short_code',
      'linked_title',
      'locked',
      'mine',
      'mutual_aid',
      'pinned',
      'published_at',
      'revision',
      'school',
      'short_code',
      'state',
      'tags',
      'title',
      'unavailable_reason',
      'updated_at',
      'zone',
    ],
  );
  return CommunityPostObject(
    anonymous: json['anonymous'] as bool,
    anonymousLabel: json['anonymous_label'] as String?,
    author: json['author'] == null
        ? null
        : CommunityAuthor.fromJson(json['author'] as Map<String, dynamic>),
    body: json['body'] as String,
    campus: json['campus'] as String,
    channel: json['channel'] as String,
    commentCount: CommunityPostObject._read_commentCount(json['comment_count']),
    createdAt: CommunityPostObject._read_createdAt(json['created_at']),
    id: json['id'] as String,
    images: (json['images'] as List<dynamic>)
        .map((e) => CommunityImage.fromJson(e as Map<String, dynamic>))
        .toList(),
    likeCount: CommunityPostObject._read_likeCount(json['like_count']),
    liked: json['liked'] as bool,
    linkedCard: json['linked_card'] == null
        ? null
        : CommunityLinkedCard.fromJson(
            json['linked_card'] as Map<String, dynamic>,
          ),
    linkedId: json['linked_id'] as String?,
    linkedKind: json['linked_kind'] as String?,
    linkedShortCode: json['linked_short_code'] as String?,
    linkedTitle: json['linked_title'] as String?,
    locked: json['locked'] as bool,
    mine: json['mine'] as bool,
    mutualAid: json['mutual_aid'] == null
        ? null
        : MutualAid.fromJson(json['mutual_aid'] as Map<String, dynamic>),
    pinned: json['pinned'] as bool,
    publishedAt: CommunityPostObject._read_publishedAt(json['published_at']),
    revision: CommunityPostObject._read_revision(json['revision']),
    school: json['school'] as String,
    shortCode: json['short_code'] as String,
    state: CommunityPostObject._read_state(json['state']),
    tags: (json['tags'] as List<dynamic>).map((e) => e as String).toList(),
    title: json['title'] as String,
    unavailableReason: CommunityPostObject._read_unavailableReason(
      json['unavailable_reason'],
    ),
    updatedAt: CommunityPostObject._read_updatedAt(json['updated_at']),
    zone: CommunityPostObject._read_zone(json['zone']),
  );
}

Map<String, dynamic> _$CommunityPostObjectToJson(
  CommunityPostObject instance,
) => <String, dynamic>{
  'anonymous': instance.anonymous,
  'anonymous_label': ?instance.anonymousLabel,
  'author': instance.author?.toJson(),
  'body': instance.body,
  'campus': instance.campus,
  'channel': instance.channel,
  'comment_count': ?CommunityPostObject._write_commentCount(
    instance.commentCount,
  ),
  'created_at': ?CommunityPostObject._write_createdAt(instance.createdAt),
  'id': instance.id,
  'images': instance.images.map((e) => e.toJson()).toList(),
  'like_count': ?CommunityPostObject._write_likeCount(instance.likeCount),
  'liked': instance.liked,
  'linked_card': ?instance.linkedCard?.toJson(),
  'linked_id': ?instance.linkedId,
  'linked_kind': ?instance.linkedKind,
  'linked_short_code': ?instance.linkedShortCode,
  'linked_title': ?instance.linkedTitle,
  'locked': instance.locked,
  'mine': instance.mine,
  'mutual_aid': ?instance.mutualAid?.toJson(),
  'pinned': instance.pinned,
  'published_at': ?CommunityPostObject._write_publishedAt(instance.publishedAt),
  'revision': ?CommunityPostObject._write_revision(instance.revision),
  'school': instance.school,
  'short_code': instance.shortCode,
  'state': ?CommunityPostObject._write_state(instance.state),
  'tags': instance.tags,
  'title': instance.title,
  'unavailable_reason': ?CommunityPostObject._write_unavailableReason(
    instance.unavailableReason,
  ),
  'updated_at': ?CommunityPostObject._write_updatedAt(instance.updatedAt),
  'zone': ?CommunityPostObject._write_zone(instance.zone),
};

UnavailablePost _$UnavailablePostFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['id', 'short_code', 'unavailable_reason'],
    requiredKeys: const ['id', 'short_code', 'unavailable_reason'],
    disallowNullValues: const ['id', 'short_code', 'unavailable_reason'],
  );
  return UnavailablePost(
    id: json['id'] as String,
    shortCode: json['short_code'] as String,
    unavailableReason: UnavailablePost._read_unavailableReason(
      json['unavailable_reason'],
    ),
  );
}

Map<String, dynamic> _$UnavailablePostToJson(UnavailablePost instance) =>
    <String, dynamic>{
      'id': instance.id,
      'short_code': instance.shortCode,
      'unavailable_reason': ?UnavailablePost._write_unavailableReason(
        instance.unavailableReason,
      ),
    };
