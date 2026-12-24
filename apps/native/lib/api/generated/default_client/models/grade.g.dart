// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'grade.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

GradeObject _$GradeObjectFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['scale', 'value'],
    requiredKeys: const ['scale', 'value'],
    disallowNullValues: const ['scale', 'value'],
  );
  return GradeObject(
    scale: GradeObject._read_scale(json['scale']),
    value: GradeObject._read_value(json['value']),
  );
}

Map<String, dynamic> _$GradeObjectToJson(GradeObject instance) =>
    <String, dynamic>{
      'scale': ?GradeObject._write_scale(instance.scale),
      'value': ?GradeObject._write_value(instance.value),
    };

GradeObject2 _$GradeObject2FromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['scale', 'value'],
    requiredKeys: const ['scale', 'value'],
    disallowNullValues: const ['scale', 'value'],
  );
  return GradeObject2(
    scale: GradeObject2._read_scale(json['scale']),
    value: GradeObject2._read_value(json['value']),
  );
}

Map<String, dynamic> _$GradeObject2ToJson(GradeObject2 instance) =>
    <String, dynamic>{
      'scale': ?GradeObject2._write_scale(instance.scale),
      'value': ?GradeObject2._write_value(instance.value),
    };

GradeObject3 _$GradeObject3FromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['scale', 'value'],
    requiredKeys: const ['scale', 'value'],
    disallowNullValues: const ['scale', 'value'],
  );
  return GradeObject3(
    scale: GradeObject3._read_scale(json['scale']),
    value: GradeObject3._read_value(json['value']),
  );
}

Map<String, dynamic> _$GradeObject3ToJson(GradeObject3 instance) =>
    <String, dynamic>{
      'scale': ?GradeObject3._write_scale(instance.scale),
      'value': ?GradeObject3._write_value(instance.value),
    };

GradeObject4 _$GradeObject4FromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['scale'],
    requiredKeys: const ['scale'],
    disallowNullValues: const ['scale'],
  );
  return GradeObject4(scale: GradeObject4._read_scale(json['scale']));
}

Map<String, dynamic> _$GradeObject4ToJson(GradeObject4 instance) =>
    <String, dynamic>{'scale': ?GradeObject4._write_scale(instance.scale)};
