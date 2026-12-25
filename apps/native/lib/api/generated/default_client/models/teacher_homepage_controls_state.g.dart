// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'teacher_homepage_controls_state.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TeacherHomepageControlsState _$TeacherHomepageControlsStateFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'independent',
      'override_photo_asset_id',
      'override_photo_height',
      'override_photo_width',
      'page_visibility',
      'revision',
      'rules',
      'school_id',
      'teacher_id',
      'updated_at',
    ],
    requiredKeys: const [
      'independent',
      'page_visibility',
      'revision',
      'rules',
      'school_id',
      'teacher_id',
    ],
    disallowNullValues: const [
      'independent',
      'override_photo_asset_id',
      'override_photo_height',
      'override_photo_width',
      'page_visibility',
      'revision',
      'rules',
      'school_id',
      'teacher_id',
      'updated_at',
    ],
  );
  return TeacherHomepageControlsState(
    independent: json['independent'] as bool,
    overridePhotoAssetId: json['override_photo_asset_id'] as String?,
    overridePhotoHeight: TeacherHomepageControlsState._read_overridePhotoHeight(
      json['override_photo_height'],
    ),
    overridePhotoWidth: TeacherHomepageControlsState._read_overridePhotoWidth(
      json['override_photo_width'],
    ),
    pageVisibility: TeacherHomepageControlsState._read_pageVisibility(
      json['page_visibility'],
    ),
    revision: TeacherHomepageControlsState._read_revision(json['revision']),
    rules: (json['rules'] as List<dynamic>)
        .map((e) => HomepageFieldRule.fromJson(e as Map<String, dynamic>))
        .toList(),
    schoolId: json['school_id'] as String,
    teacherId: json['teacher_id'] as String,
    updatedAt: TeacherHomepageControlsState._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$TeacherHomepageControlsStateToJson(
  TeacherHomepageControlsState instance,
) => <String, dynamic>{
  'independent': instance.independent,
  'override_photo_asset_id': ?instance.overridePhotoAssetId,
  'override_photo_height':
      ?TeacherHomepageControlsState._write_overridePhotoHeight(
        instance.overridePhotoHeight,
      ),
  'override_photo_width':
      ?TeacherHomepageControlsState._write_overridePhotoWidth(
        instance.overridePhotoWidth,
      ),
  'page_visibility': ?TeacherHomepageControlsState._write_pageVisibility(
    instance.pageVisibility,
  ),
  'revision': ?TeacherHomepageControlsState._write_revision(instance.revision),
  'rules': instance.rules.map((e) => e.toJson()).toList(),
  'school_id': instance.schoolId,
  'teacher_id': instance.teacherId,
  'updated_at': ?TeacherHomepageControlsState._write_updatedAt(
    instance.updatedAt,
  ),
};
