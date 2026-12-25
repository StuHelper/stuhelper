// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'eligibility_item.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

EligibilityItem _$EligibilityItemFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['action', 'allowed', 'missing_conditions'],
    requiredKeys: const ['action', 'allowed', 'missing_conditions'],
    disallowNullValues: const ['action', 'allowed', 'missing_conditions'],
  );
  return EligibilityItem(
    action: json['action'] as String,
    allowed: json['allowed'] as bool,
    missingConditions: (json['missing_conditions'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
  );
}

Map<String, dynamic> _$EligibilityItemToJson(EligibilityItem instance) =>
    <String, dynamic>{
      'action': instance.action,
      'allowed': instance.allowed,
      'missing_conditions': instance.missingConditions,
    };
