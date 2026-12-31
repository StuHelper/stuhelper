// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'closure_status.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ClosureStatus _$ClosureStatusFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'closure_effective_at',
      'closure_requested_at',
      'cooling_days',
      'status',
    ],
    requiredKeys: const ['cooling_days', 'status'],
    disallowNullValues: const [
      'closure_effective_at',
      'closure_requested_at',
      'cooling_days',
      'status',
    ],
  );
  return ClosureStatus(
    closureEffectiveAt: ClosureStatus._read_closureEffectiveAt(
      json['closure_effective_at'],
    ),
    closureRequestedAt: ClosureStatus._read_closureRequestedAt(
      json['closure_requested_at'],
    ),
    coolingDays: ClosureStatus._read_coolingDays(json['cooling_days']),
    status: json['status'] as String,
  );
}

Map<String, dynamic> _$ClosureStatusToJson(ClosureStatus instance) =>
    <String, dynamic>{
      'closure_effective_at': ?ClosureStatus._write_closureEffectiveAt(
        instance.closureEffectiveAt,
      ),
      'closure_requested_at': ?ClosureStatus._write_closureRequestedAt(
        instance.closureRequestedAt,
      ),
      'cooling_days': ?ClosureStatus._write_coolingDays(instance.coolingDays),
      'status': instance.status,
    };
