// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'start_legal_reading_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

StartLegalReadingRequest _$StartLegalReadingRequestFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['locale'],
    disallowNullValues: const ['locale'],
  );
  return StartLegalReadingRequest(locale: json['locale'] as String?);
}

Map<String, dynamic> _$StartLegalReadingRequestToJson(
  StartLegalReadingRequest instance,
) => <String, dynamic>{'locale': ?instance.locale};
