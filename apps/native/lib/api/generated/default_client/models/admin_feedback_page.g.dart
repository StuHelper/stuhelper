// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'admin_feedback_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AdminFeedbackPage _$AdminFeedbackPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return AdminFeedbackPage(
    items: (json['items'] as List<dynamic>)
        .map((e) => AdminFeedbackTicket.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$AdminFeedbackPageToJson(AdminFeedbackPage instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': ?instance.nextCursor,
    };
