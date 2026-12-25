// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'homepage_field_selector.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

HomepageFieldSelector _$HomepageFieldSelectorFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['field', 'label'],
    requiredKeys: const ['field'],
    disallowNullValues: const ['field', 'label'],
  );
  return HomepageFieldSelector(
    field: HomepageFieldSelector._read_field(json['field']),
    label: json['label'] as String?,
  );
}

Map<String, dynamic> _$HomepageFieldSelectorToJson(
  HomepageFieldSelector instance,
) => <String, dynamic>{
  'field': ?HomepageFieldSelector._write_field(instance.field),
  'label': ?instance.label,
};
