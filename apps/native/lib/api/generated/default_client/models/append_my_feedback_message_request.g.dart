// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'append_my_feedback_message_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AppendMyFeedbackMessageRequest _$AppendMyFeedbackMessageRequestFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['body', 'media_asset_ids'],
    requiredKeys: const ['body'],
    disallowNullValues: const ['body'],
  );
  return AppendMyFeedbackMessageRequest(
    body: json['body'] as String,
    mediaAssetIds: (json['media_asset_ids'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
  );
}

Map<String, dynamic> _$AppendMyFeedbackMessageRequestToJson(
  AppendMyFeedbackMessageRequest instance,
) => <String, dynamic>{
  'body': instance.body,
  'media_asset_ids': ?instance.mediaAssetIds,
};
