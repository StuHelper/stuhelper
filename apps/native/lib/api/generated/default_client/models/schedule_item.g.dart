// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'schedule_item.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ScheduleItem _$ScheduleItemFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'class_name',
      'course_code',
      'course_name',
      'course_short_code',
      'enrollment',
      'meetings',
      'timetable',
    ],
    requiredKeys: const [
      'class_name',
      'course_code',
      'course_name',
      'course_short_code',
      'enrollment',
      'meetings',
    ],
    disallowNullValues: const [
      'class_name',
      'course_code',
      'course_name',
      'course_short_code',
      'enrollment',
      'meetings',
      'timetable',
    ],
  );
  return ScheduleItem(
    className: json['class_name'] as String,
    courseCode: json['course_code'] as String,
    courseName: json['course_name'] as String,
    courseShortCode: json['course_short_code'] as String,
    enrollment: UserEnrollment.fromJson(
      json['enrollment'] as Map<String, dynamic>,
    ),
    meetings: (json['meetings'] as List<dynamic>)
        .map((e) => ClassSchedule.fromJson(e as Map<String, dynamic>))
        .toList(),
    timetable: json['timetable'] == null
        ? null
        : Timetable.fromJson(json['timetable'] as Map<String, dynamic>),
  );
}

Map<String, dynamic> _$ScheduleItemToJson(ScheduleItem instance) =>
    <String, dynamic>{
      'class_name': instance.className,
      'course_code': instance.courseCode,
      'course_name': instance.courseName,
      'course_short_code': instance.courseShortCode,
      'enrollment': instance.enrollment.toJson(),
      'meetings': instance.meetings.map((e) => e.toJson()).toList(),
      'timetable': ?instance.timetable?.toJson(),
    };
