// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'member_feedback_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

MemberFeedbackPage _$MemberFeedbackPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return MemberFeedbackPage(
    items: (json['items'] as List<dynamic>)
        .map((e) => MemberFeedbackTicket.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$MemberFeedbackPageToJson(MemberFeedbackPage instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': ?instance.nextCursor,
    };
