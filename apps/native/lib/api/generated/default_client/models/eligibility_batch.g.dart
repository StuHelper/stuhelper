// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'eligibility_batch.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

EligibilityBatch _$EligibilityBatchFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'school'],
    requiredKeys: const ['items', 'school'],
    disallowNullValues: const ['items', 'school'],
  );
  return EligibilityBatch(
    items: (json['items'] as List<dynamic>)
        .map((e) => EligibilityItem.fromJson(e as Map<String, dynamic>))
        .toList(),
    school: json['school'] as String,
  );
}

Map<String, dynamic> _$EligibilityBatchToJson(EligibilityBatch instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'school': instance.school,
    };
