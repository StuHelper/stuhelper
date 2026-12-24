// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'vote_result.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

VoteResult _$VoteResultFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['downvotes', 'upvotes', 'vote'],
    requiredKeys: const ['downvotes', 'upvotes', 'vote'],
    disallowNullValues: const ['downvotes', 'upvotes', 'vote'],
  );
  return VoteResult(
    downvotes: VoteResult._read_downvotes(json['downvotes']),
    upvotes: VoteResult._read_upvotes(json['upvotes']),
    vote: VoteResult._read_vote(json['vote']),
  );
}

Map<String, dynamic> _$VoteResultToJson(VoteResult instance) =>
    <String, dynamic>{
      'downvotes': ?VoteResult._write_downvotes(instance.downvotes),
      'upvotes': ?VoteResult._write_upvotes(instance.upvotes),
      'vote': ?VoteResult._write_vote(instance.vote),
    };
