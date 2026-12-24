// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'closure.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Closure _$ClosureFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['closure_effective_at'],
    requiredKeys: const ['closure_effective_at'],
    disallowNullValues: const ['closure_effective_at'],
  );
  return Closure(
    closureEffectiveAt: Closure._read_closureEffectiveAt(
      json['closure_effective_at'],
    ),
  );
}

Map<String, dynamic> _$ClosureToJson(Closure instance) => <String, dynamic>{
  'closure_effective_at': ?Closure._write_closureEffectiveAt(
    instance.closureEffectiveAt,
  ),
};
