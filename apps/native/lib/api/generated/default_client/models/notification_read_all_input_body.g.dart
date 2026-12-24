// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'notification_read_all_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

NotificationReadAllInputBody _$NotificationReadAllInputBodyFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['box'],
    disallowNullValues: const ['box'],
  );
  return NotificationReadAllInputBody(
    box: NotificationReadAllInputBody._read_box(json['box']),
  );
}

Map<String, dynamic> _$NotificationReadAllInputBodyToJson(
  NotificationReadAllInputBody instance,
) => <String, dynamic>{
  'box': ?NotificationReadAllInputBody._write_box(instance.box),
};
