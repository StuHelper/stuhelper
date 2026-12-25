// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'popular_item.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PopularItem _$PopularItemFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'code',
      'id',
      'kind',
      'name',
      'refreshed_at',
      'samples',
      'score',
      'short_code',
      'subtitle',
    ],
    requiredKeys: const [
      'code',
      'id',
      'kind',
      'name',
      'refreshed_at',
      'samples',
      'score',
      'short_code',
      'subtitle',
    ],
    disallowNullValues: const [
      'code',
      'id',
      'kind',
      'name',
      'refreshed_at',
      'samples',
      'score',
      'short_code',
      'subtitle',
    ],
  );
  return PopularItem(
    code: json['code'] as String,
    id: json['id'] as String,
    kind: PopularItem._read_kind(json['kind']),
    name: json['name'] as String,
    refreshedAt: PopularItem._read_refreshedAt(json['refreshed_at']),
    samples: PopularItem._read_samples(json['samples']),
    score: json['score'] as num,
    shortCode: json['short_code'] as String,
    subtitle: json['subtitle'] as String,
  );
}

Map<String, dynamic> _$PopularItemToJson(PopularItem instance) =>
    <String, dynamic>{
      'code': instance.code,
      'id': instance.id,
      'kind': ?PopularItem._write_kind(instance.kind),
      'name': instance.name,
      'refreshed_at': ?PopularItem._write_refreshedAt(instance.refreshedAt),
      'samples': ?PopularItem._write_samples(instance.samples),
      'score': instance.score,
      'short_code': instance.shortCode,
      'subtitle': instance.subtitle,
    };
