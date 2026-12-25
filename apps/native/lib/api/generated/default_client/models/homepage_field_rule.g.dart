// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'homepage_field_rule.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

HomepageFieldRule _$HomepageFieldRuleFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['field', 'hidden', 'override'],
    requiredKeys: const ['field', 'hidden'],
    disallowNullValues: const ['field', 'hidden', 'override'],
  );
  return HomepageFieldRule(
    field: HomepageFieldSelector.fromJson(
      json['field'] as Map<String, dynamic>,
    ),
    hidden: json['hidden'] as bool,
    override: json['override'] == null
        ? null
        : HomepageFieldOverride.fromJson(
            json['override'] as Map<String, dynamic>,
          ),
  );
}

Map<String, dynamic> _$HomepageFieldRuleToJson(HomepageFieldRule instance) =>
    <String, dynamic>{
      'field': instance.field.toJson(),
      'hidden': instance.hidden,
      'override': ?instance.override?.toJson(),
    };
