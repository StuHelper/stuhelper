// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'class_assignment_input.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ClassAssignmentInput _$ClassAssignmentInputFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['role', 'teacher_id'],
    requiredKeys: const ['teacher_id'],
    disallowNullValues: const ['role', 'teacher_id'],
  );
  return ClassAssignmentInput(
    role: ClassAssignmentInput._presentValue(json, 'role') == null
        ? ClassAssignmentInputRole.instructor
        : ClassAssignmentInput._read_role(
            ClassAssignmentInput._presentValue(json, 'role') as Object,
          ),
    teacherId: json['teacher_id'] as String,
  );
}

Map<String, dynamic> _$ClassAssignmentInputToJson(
  ClassAssignmentInput instance,
) => <String, dynamic>{
  'role': ?ClassAssignmentInput._write_role(instance.role),
  'teacher_id': instance.teacherId,
};
