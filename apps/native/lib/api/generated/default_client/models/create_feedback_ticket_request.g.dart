// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'create_feedback_ticket_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CreateFeedbackTicketRequest _$CreateFeedbackTicketRequestFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['body', 'category', 'media_asset_ids', 'subject'],
    requiredKeys: const ['body', 'category', 'subject'],
    disallowNullValues: const ['body', 'category', 'subject'],
  );
  return CreateFeedbackTicketRequest(
    body: json['body'] as String,
    category: CreateFeedbackTicketRequest._read_category(json['category']),
    mediaAssetIds: (json['media_asset_ids'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    subject: json['subject'] as String,
  );
}

Map<String, dynamic> _$CreateFeedbackTicketRequestToJson(
  CreateFeedbackTicketRequest instance,
) => <String, dynamic>{
  'body': instance.body,
  'category': ?CreateFeedbackTicketRequest._write_category(instance.category),
  'media_asset_ids': ?instance.mediaAssetIds,
  'subject': instance.subject,
};
