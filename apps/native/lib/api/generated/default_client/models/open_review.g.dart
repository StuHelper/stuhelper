// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'open_review.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OpenReview _$OpenReviewFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'assessment_method',
      'body',
      'created_at',
      'downvotes',
      'id',
      'kind',
      'published_at',
      'ratings',
      'reply_count',
      'short_code',
      'target_id',
      'target_kind',
      'target_name',
      'target_short_code',
      'title',
      'upvotes',
    ],
    requiredKeys: const [
      'assessment_method',
      'body',
      'created_at',
      'downvotes',
      'id',
      'kind',
      'ratings',
      'reply_count',
      'short_code',
      'target_id',
      'target_kind',
      'target_name',
      'target_short_code',
      'title',
      'upvotes',
    ],
    disallowNullValues: const [
      'assessment_method',
      'body',
      'created_at',
      'downvotes',
      'id',
      'kind',
      'published_at',
      'ratings',
      'reply_count',
      'short_code',
      'target_id',
      'target_kind',
      'target_name',
      'target_short_code',
      'title',
      'upvotes',
    ],
  );
  return OpenReview(
    assessmentMethod: json['assessment_method'] as String,
    body: json['body'] as String,
    createdAt: OpenReview._read_createdAt(json['created_at']),
    downvotes: OpenReview._read_downvotes(json['downvotes']),
    id: json['id'] as String,
    kind: json['kind'] as String,
    publishedAt: OpenReview._read_publishedAt(json['published_at']),
    ratings: OpenReview._read_ratings(json['ratings']),
    replyCount: OpenReview._read_replyCount(json['reply_count']),
    shortCode: json['short_code'] as String,
    targetId: json['target_id'] as String,
    targetKind: json['target_kind'] as String,
    targetName: json['target_name'] as String,
    targetShortCode: json['target_short_code'] as String,
    title: json['title'] as String,
    upvotes: OpenReview._read_upvotes(json['upvotes']),
  );
}

Map<String, dynamic> _$OpenReviewToJson(OpenReview instance) =>
    <String, dynamic>{
      'assessment_method': instance.assessmentMethod,
      'body': instance.body,
      'created_at': ?OpenReview._write_createdAt(instance.createdAt),
      'downvotes': ?OpenReview._write_downvotes(instance.downvotes),
      'id': instance.id,
      'kind': instance.kind,
      'published_at': ?OpenReview._write_publishedAt(instance.publishedAt),
      'ratings': ?OpenReview._write_ratings(instance.ratings),
      'reply_count': ?OpenReview._write_replyCount(instance.replyCount),
      'short_code': instance.shortCode,
      'target_id': instance.targetId,
      'target_kind': instance.targetKind,
      'target_name': instance.targetName,
      'target_short_code': instance.targetShortCode,
      'title': instance.title,
      'upvotes': ?OpenReview._write_upvotes(instance.upvotes),
    };
