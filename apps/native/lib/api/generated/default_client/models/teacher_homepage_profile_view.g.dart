// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'teacher_homepage_profile_view.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TeacherHomepageProfileView _$TeacherHomepageProfileViewFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'biography_html',
      'body_media',
      'degree',
      'discipline',
      'education',
      'email',
      'extra_fields',
      'fetched_at',
      'hire_date',
      'name',
      'office_location',
      'phone',
      'photo',
      'position',
      'research_html',
      'sections',
      'source_url',
      'supervisors',
      'unit',
    ],
    requiredKeys: const [
      'body_media',
      'extra_fields',
      'sections',
      'supervisors',
    ],
    disallowNullValues: const [
      'biography_html',
      'body_media',
      'degree',
      'discipline',
      'education',
      'email',
      'extra_fields',
      'fetched_at',
      'hire_date',
      'name',
      'office_location',
      'phone',
      'photo',
      'position',
      'research_html',
      'sections',
      'source_url',
      'supervisors',
      'unit',
    ],
  );
  return TeacherHomepageProfileView(
    biographyHtml: json['biography_html'] as String?,
    bodyMedia: (json['body_media'] as List<dynamic>)
        .map((e) => HomepageBodyMediaItem.fromJson(e as Map<String, dynamic>))
        .toList(),
    degree: json['degree'] as String?,
    discipline: json['discipline'] as String?,
    education: json['education'] as String?,
    email: json['email'] as String?,
    extraFields: (json['extra_fields'] as List<dynamic>)
        .map((e) => TeacherHomepageField.fromJson(e as Map<String, dynamic>))
        .toList(),
    fetchedAt: TeacherHomepageProfileView._read_fetchedAt(json['fetched_at']),
    hireDate: json['hire_date'] as String?,
    name: json['name'] as String?,
    officeLocation: json['office_location'] as String?,
    phone: json['phone'] as String?,
    photo: json['photo'] == null
        ? null
        : HomepagePhotoInfo.fromJson(json['photo'] as Map<String, dynamic>),
    position: json['position'] as String?,
    researchHtml: json['research_html'] as String?,
    sections: (json['sections'] as List<dynamic>)
        .map((e) => TeacherHomepageSection.fromJson(e as Map<String, dynamic>))
        .toList(),
    sourceUrl: json['source_url'] as String?,
    supervisors: (json['supervisors'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    unit: json['unit'] as String?,
  );
}

Map<String, dynamic> _$TeacherHomepageProfileViewToJson(
  TeacherHomepageProfileView instance,
) => <String, dynamic>{
  'biography_html': ?instance.biographyHtml,
  'body_media': instance.bodyMedia.map((e) => e.toJson()).toList(),
  'degree': ?instance.degree,
  'discipline': ?instance.discipline,
  'education': ?instance.education,
  'email': ?instance.email,
  'extra_fields': instance.extraFields.map((e) => e.toJson()).toList(),
  'fetched_at': ?TeacherHomepageProfileView._write_fetchedAt(
    instance.fetchedAt,
  ),
  'hire_date': ?instance.hireDate,
  'name': ?instance.name,
  'office_location': ?instance.officeLocation,
  'phone': ?instance.phone,
  'photo': ?instance.photo?.toJson(),
  'position': ?instance.position,
  'research_html': ?instance.researchHtml,
  'sections': instance.sections.map((e) => e.toJson()).toList(),
  'source_url': ?instance.sourceUrl,
  'supervisors': instance.supervisors,
  'unit': ?instance.unit,
};
