// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'create_term.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CreateTerm _$CreateTermFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'code',
      'ends_on',
      'name',
      'reason',
      'starts_on',
      'status',
    ],
    requiredKeys: const ['code', 'ends_on', 'name', 'starts_on'],
    disallowNullValues: const [
      'code',
      'ends_on',
      'name',
      'reason',
      'starts_on',
      'status',
    ],
  );
  return CreateTerm(
    code: json['code'] as String,
    endsOn: json['ends_on'] as String,
    name: json['name'] as String,
    reason: json['reason'] as String?,
    startsOn: json['starts_on'] as String,
    status: CreateTerm._presentValue(json, 'status') == null
        ? CreateTermStatus.active
        : CreateTerm._read_status(
            CreateTerm._presentValue(json, 'status') as Object,
          ),
  );
}

Map<String, dynamic> _$CreateTermToJson(CreateTerm instance) =>
    <String, dynamic>{
      'code': instance.code,
      'ends_on': instance.endsOn,
      'name': instance.name,
      'reason': ?instance.reason,
      'starts_on': instance.startsOn,
      'status': ?CreateTerm._write_status(instance.status),
    };
