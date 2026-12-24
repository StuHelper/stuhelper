// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'download_ticket_result.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DownloadTicketResult _$DownloadTicketResultFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['download_path'],
    requiredKeys: const ['download_path'],
    disallowNullValues: const ['download_path'],
  );
  return DownloadTicketResult(downloadPath: json['download_path'] as String);
}

Map<String, dynamic> _$DownloadTicketResultToJson(
  DownloadTicketResult instance,
) => <String, dynamic>{'download_path': instance.downloadPath};
