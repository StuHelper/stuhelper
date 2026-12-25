// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'confirm_legal_reading_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ConfirmLegalReadingRequest _$ConfirmLegalReadingRequestFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['digest', 'locale', 'scrolled_to_end', 'version'],
    requiredKeys: const ['digest', 'scrolled_to_end', 'version'],
    disallowNullValues: const [
      'digest',
      'locale',
      'scrolled_to_end',
      'version',
    ],
  );
  return ConfirmLegalReadingRequest(
    digest: json['digest'] as String,
    locale: json['locale'] as String?,
    scrolledToEnd: json['scrolled_to_end'] as bool,
    version: json['version'] as String,
  );
}

Map<String, dynamic> _$ConfirmLegalReadingRequestToJson(
  ConfirmLegalReadingRequest instance,
) => <String, dynamic>{
  'digest': instance.digest,
  'locale': ?instance.locale,
  'scrolled_to_end': instance.scrolledToEnd,
  'version': instance.version,
};
