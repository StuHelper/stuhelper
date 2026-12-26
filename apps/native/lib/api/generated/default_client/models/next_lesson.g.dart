// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'next_lesson.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

NextLesson _$NextLessonFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'course_id',
      'course_name',
      'course_short_code',
      'end_period',
      'ends_at',
      'location',
      'start_period',
      'starts_at',
      'teachers',
    ],
    requiredKeys: const [
      'course_id',
      'course_name',
      'course_short_code',
      'end_period',
      'ends_at',
      'location',
      'start_period',
      'starts_at',
      'teachers',
    ],
    disallowNullValues: const [
      'course_id',
      'course_name',
      'course_short_code',
      'end_period',
      'ends_at',
      'location',
      'start_period',
      'starts_at',
      'teachers',
    ],
  );
  return NextLesson(
    courseId: json['course_id'] as String,
    courseName: json['course_name'] as String,
    courseShortCode: json['course_short_code'] as String,
    endPeriod: NextLesson._read_endPeriod(json['end_period']),
    endsAt: NextLesson._read_endsAt(json['ends_at']),
    location: json['location'] as String,
    startPeriod: NextLesson._read_startPeriod(json['start_period']),
    startsAt: NextLesson._read_startsAt(json['starts_at']),
    teachers: (json['teachers'] as List<dynamic>)
        .map((e) => TeacherRef.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$NextLessonToJson(NextLesson instance) =>
    <String, dynamic>{
      'course_id': instance.courseId,
      'course_name': instance.courseName,
      'course_short_code': instance.courseShortCode,
      'end_period': ?NextLesson._write_endPeriod(instance.endPeriod),
      'ends_at': ?NextLesson._write_endsAt(instance.endsAt),
      'location': instance.location,
      'start_period': ?NextLesson._write_startPeriod(instance.startPeriod),
      'starts_at': ?NextLesson._write_startsAt(instance.startsAt),
      'teachers': instance.teachers.map((e) => e.toJson()).toList(),
    };
