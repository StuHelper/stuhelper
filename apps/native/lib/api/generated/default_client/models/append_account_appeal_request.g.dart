// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'append_account_appeal_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AppendAccountAppealRequest _$AppendAccountAppealRequestFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['body'],
    requiredKeys: const ['body'],
    disallowNullValues: const ['body'],
  );
  return AppendAccountAppealRequest(body: json['body'] as String);
}

Map<String, dynamic> _$AppendAccountAppealRequestToJson(
  AppendAccountAppealRequest instance,
) => <String, dynamic>{'body': instance.body};
