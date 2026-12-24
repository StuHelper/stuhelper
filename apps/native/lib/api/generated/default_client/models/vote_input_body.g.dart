// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'vote_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

VoteInputBody _$VoteInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['vote'],
    requiredKeys: const ['vote'],
    disallowNullValues: const ['vote'],
  );
  return VoteInputBody(vote: VoteInputBody._read_vote(json['vote']));
}

Map<String, dynamic> _$VoteInputBodyToJson(VoteInputBody instance) =>
    <String, dynamic>{'vote': ?VoteInputBody._write_vote(instance.vote)};
