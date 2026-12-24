// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'my_review_vote.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

MyReviewVote _$MyReviewVoteFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['review_id', 'short_code', 'vote'],
    requiredKeys: const ['review_id', 'short_code', 'vote'],
    disallowNullValues: const ['review_id', 'short_code', 'vote'],
  );
  return MyReviewVote(
    reviewId: json['review_id'] as String,
    shortCode: json['short_code'] as String,
    vote: MyReviewVote._read_vote(json['vote']),
  );
}

Map<String, dynamic> _$MyReviewVoteToJson(MyReviewVote instance) =>
    <String, dynamic>{
      'review_id': instance.reviewId,
      'short_code': instance.shortCode,
      'vote': ?MyReviewVote._write_vote(instance.vote),
    };
