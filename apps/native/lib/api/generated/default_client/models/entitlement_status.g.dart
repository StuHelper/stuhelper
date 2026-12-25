// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'entitlement_status.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

EntitlementStatus _$EntitlementStatusFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'covered_by_plan',
      'price_cny_minor',
      'price_points',
      'unlocked',
    ],
    requiredKeys: const ['covered_by_plan', 'unlocked'],
    disallowNullValues: const [
      'covered_by_plan',
      'price_cny_minor',
      'price_points',
      'unlocked',
    ],
  );
  return EntitlementStatus(
    coveredByPlan: json['covered_by_plan'] as bool,
    priceCnyMinor: EntitlementStatus._read_priceCnyMinor(
      json['price_cny_minor'],
    ),
    pricePoints: EntitlementStatus._read_pricePoints(json['price_points']),
    unlocked: json['unlocked'] as bool,
  );
}

Map<String, dynamic> _$EntitlementStatusToJson(
  EntitlementStatus instance,
) => <String, dynamic>{
  'covered_by_plan': instance.coveredByPlan,
  'price_cny_minor': ?EntitlementStatus._write_priceCnyMinor(
    instance.priceCnyMinor,
  ),
  'price_points': ?EntitlementStatus._write_pricePoints(instance.pricePoints),
  'unlocked': instance.unlocked,
};
