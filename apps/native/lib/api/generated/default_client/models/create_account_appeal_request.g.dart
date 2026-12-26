// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'create_account_appeal_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CreateAccountAppealRequest _$CreateAccountAppealRequestFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['body', 'subject'],
    requiredKeys: const ['body', 'subject'],
    disallowNullValues: const ['body', 'subject'],
  );
  return CreateAccountAppealRequest(
    body: json['body'] as String,
    subject: json['subject'] as String,
  );
}

Map<String, dynamic> _$CreateAccountAppealRequestToJson(
  CreateAccountAppealRequest instance,
) => <String, dynamic>{'body': instance.body, 'subject': instance.subject};
